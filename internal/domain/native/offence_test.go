package native

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func TestTargetPlan(t *testing.T) {
	b, err := os.ReadFile("../../../testdata/native/dps.json")
	if err != nil {
		t.Fatal(err)
	}
	var p Plan
	if err = json.Unmarshal(b, &p); err != nil {
		t.Fatal(err)
	}
	r, err := Calculate(p, "")
	if err != nil {
		t.Fatal(err)
	}
	if clientmeta.ClientBuild() != "27615557" || r.Status != "partial" || r.Tree != "1.0.1" {
		t.Fatal(r.Tree, r.Status)
	}
	// Крит даёт 200 до защиты цели. Яд и кровь используют эту базу один раз.
	expectStats(t, r.Derived, map[string]float64{
		"HitDPS": 200, "EffectiveHitDPS": 120, "PoisonDPS": 42, "BleedDPS": 168,
		"AilmentDPS": 210, "TotalDPS": 330, "BleedDuration": 8, "PoisonDuration": 4,
	})
}

func TestTargetValidation(t *testing.T) {
	for _, target := range []Target{
		{Threshold: -1}, {Withered: 11}, {Withered: 0.5}, {HitsPerUse: 0.5},
		{Resist: map[string]float64{"Cold": 101}}, {Resist: map[string]float64{"Physical": -5}},
		{Chance: map[string]float64{"Poison": 101}}, {Chance: map[string]float64{"unknown": 0}},
	} {
		if target.validate() == nil {
			t.Errorf("допущена неверная цель %+v", target)
		}
	}
}

func TestAilmentWindow(t *testing.T) {
	// Две попытки с вероятностью 50%. Хотя бы один эффект в 75% случаев.
	for _, tc := range []struct {
		n, p  float64
		limit int
		want  float64
	}{
		{0, .5, 1, 0}, {2, .5, 1, .75}, {2, .5, 2, 1}, {2.5, .5, 1, .8125}, {.5, 1, 2, .5}, {100, 1, 2, 2},
	} {
		if got := expectedStacks(tc.n, tc.p, tc.limit); got != tc.want {
			t.Error(tc, got)
		}
	}
}

func TestAilmentStrongestCrit(t *testing.T) {
	s := map[string]float64{"PhysicalAverage": 150, "CritChance": 50, "CritBonus": 100, "HitDPS": 75}
	d := SkillDamage{Stats: s, Target: Target{Chance: map[string]float64{"Poison": 100}}}
	d.Calculate(.5, s)
	// В окне две попытки. В трёх случаях из четырёх есть критический яд.
	expectStats(t, s, map[string]float64{"PoisonDPS": 35, "TotalDPS": 110})
	d.Mods.Add("ExtraPoison", modifier.Base, 1, "test")
	d.Calculate(.5, s)
	expectStats(t, s, map[string]float64{"PoisonDPS": 60, "PoisonStacks": 2})
	d.Target.Chance["Poison"] = 0
	d.Mods.Add("PoisonChance", modifier.Base, 100, "test")
	d.Calculate(.5, s)
	expectStats(t, s, map[string]float64{"PoisonDPS": 0, "PoisonStacks": 0})
}

func TestFirePenetrationAndMagnitude(t *testing.T) {
	s := map[string]float64{"FireAverage": 100, "HitDPS": 100, "DotDPS": 30, "Duration": .5}
	d := SkillDamage{Stats: s, DotType: "Fire", Target: Target{Resist: map[string]float64{"Fire": 25}, Threshold: 100}}
	d.Mods.Add("Penetration.fire", modifier.Base, 30, "test")
	prior := 0.0
	d.PriorFlammability = &prior
	d.Calculate(1, s)
	expectStats(t, s, map[string]float64{"IgniteChancePerAttempt": 20, "IgniteDPS": 15 * (1 - .32768), "EffectiveDotDPS": 11.25, "EffectiveHitDPS": 100})
	d.PriorFlammability = nil
	d.Calculate(1, s)
	expectStats(t, s, map[string]float64{"FlammabilityPerAttempt": 20, "FlammabilityPct": 100, "IgniteChancePerAttempt": 100, "IgniteDPS": 15})
	d.Mods.Add("IgniteMagnitude", modifier.Increase, 20, "test")
	d.Mods.Add("DamagingMagnitude", modifier.Increase, 30, "test")
	d.Mods.Add("IgniteFaster", modifier.Increase, 25, "test")
	d.Target.Chance = map[string]float64{"Ignite": 100}
	d.Calculate(1, s)
	expectStats(t, s, map[string]float64{"IgniteDPS": 28.125, "IgniteDuration": 4})
	d.Target.Resist["Fire"] = -25
	d.Calculate(1, s)
	expectStats(t, s, map[string]float64{"EffectiveHitDPS": 125})
}

func TestShockAndWither(t *testing.T) {
	s := map[string]float64{"LightningAverage": 100, "HitDPS": 100, "DotDPS": 100, "Duration": 5}
	d := SkillDamage{Stats: s, DotType: "Chaos", Target: Target{Threshold: 100, Withered: 4}}
	d.Calculate(1, s)
	expectStats(t, s, map[string]float64{"ShockChancePerAttempt": 25, "ShockTakenPct": 20 * (1 - .1001129150390625)})
	d.Target.Shocked = true
	d.Calculate(1, s)
	expectStats(t, s, map[string]float64{"EffectiveHitDPS": 120, "EffectiveDotDPS": 140, "TotalDPS": 260})
}

func TestPhysicalDotIgnoresHitReduction(t *testing.T) {
	s := map[string]float64{"DotDPS": 80, "Duration": 4, "PhysicalAverage": 100, "HitDPS": 100}
	d := SkillDamage{Stats: s, DotType: "Physical", Target: Target{Resist: map[string]float64{"Physical": 75}}}
	d.Calculate(1, s)
	expectStats(t, s, map[string]float64{"EffectiveHitDPS": 25, "EffectiveDotDPS": 80, "TotalDPS": 105})
}

func TestStrongerShockReplacesExternal(t *testing.T) {
	s := map[string]float64{"LightningAverage": 100, "HitDPS": 12.5}
	d := SkillDamage{Stats: s, Target: Target{Shocked: true, Chance: map[string]float64{"Shock": 50}}}
	d.Mods.Add("ShockMagnitude", modifier.Increase, 50, "test")
	d.Calculate(.125, s)
	expectStats(t, s, map[string]float64{"ShockTakenPct": 25, "ShockUptimePct": 50})
}
