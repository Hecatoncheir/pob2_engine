package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestConduitUsesMaximumMana(t *testing.T) {
	mods := modifier.Additional("While you are not on Low Mana, you and Allies in your Presence have Unholy Might", "tree")
	mods = append(mods, modifier.Additional("Lose 5% of maximum Mana per Second", "tree")...)
	for _, tc := range []struct {
		free    float64
		initial string
		want    float64
	}{{40, "35", 0}, {40, "36", 30}, {30, "", 0}, {80, "", 30}} {
		m := build.Model{Config: map[string]build.ConfigValue{"initialMana": {Value: tc.initial}}}
		r := calculation.Result{Stats: map[string]float64{"Mana": 100, "ManaUnreserved": tc.free}, Modifiers: mods}
		conduit(m, &r)
		if r.Stats["LowManaThreshold"] != 35 || r.Stats["ManaLossPerSecond"] != 5 || r.Modifiers.Resolve("GainChaos", nil).Base != tc.want {
			t.Fatalf("%+v %v %v", tc, r.Stats, r.Modifiers)
		}
	}
}

func TestConduitChecksEachStrike(t *testing.T) {
	s := map[string]float64{"LowManaThreshold": 35, "ConduitActive": 1, "ConduitChaosDelta": -30, "AverageDamage": 135, "ChaosAverage": 35}
	g := damageGroup{damage: native.SkillDamage{Stats: s}}
	f := fight{mana: poolBudget{cap: 100, current: 40, loss: 5}}
	f.strikeOnce(&g, 1)
	f.advance(1)
	f.strikeOnce(&g, 2)
	f.mana.regen = 10
	f.advance(2)
	f.strikeOnce(&g, 1)
	d := g.meanDamage()
	if f.mana.current != 40 || g.conduitWeight != -60 || d.Stats["ChaosAverage"] != 35*float64(4)/3-20 || d.Stats["AverageDamage"] != 160 || s["AverageDamage"] != 135 {
		t.Fatal(f.mana, g.conduitWeight, d.Stats, s)
	}
}

func TestLossAtBoundaries(t *testing.T) {
	p := poolBudget{cap: 100, current: 100, loss: 5, regen: 2}
	p.refill(0, 40)
	if p.current != 0 || p.lost != 180 || p.recovered != 80 || p.spent != 0 {
		t.Fatal(p)
	}
	p.effects = []leechEffect{{rate: 8, end: 42}}
	p.refill(40, 44)
	if p.current != 4 || p.lost != 200 || p.restored != 16 {
		t.Fatal(p)
	}
	p.regen = 20
	p.refill(44, 54)
	if p.current != 100 || p.lost != 250 || p.recovered != 250 {
		t.Fatal(p)
	}
}

func TestPresenceBaseBeforeModifiers(t *testing.T) {
	m := build.Model{Config: map[string]build.ConfigValue{"presenceExposureBase": {Value: "20"}, "enemyUnique": {Value: "true"}}}
	r := calculation.Result{Stats: map[string]float64{}, Modifiers: modifier.Additional("Enemies in your Presence have Exposure", "tree")}
	r.Modifiers.Add("ExposureEffect", modifier.Increase, 50, "test")
	target := native.Target{Resist: map[string]float64{"Cold": 40}}
	presenceExposure(m, &r, &target)
	if target.Resist["Cold"] != 25 || r.Stats["PresenceExposurePct"] != 15 {
		t.Fatal(target, r.Stats)
	}
}

func TestStormConduitChaosIsSeparate(t *testing.T) {
	stats := map[string]float64{"LowManaThreshold": 35, "ConduitActive": 1, "ConduitChaosDelta": -45, "CritChance": 50, "CritBonus": 100, "ChaosAverage": 60, "LightningAverage": 150}
	skill := stormProfile(&damageGroup{damage: native.SkillDamage{Stats: stats}})
	run := stormRun{stormPlan: &stormPlan{target: native.Target{Resist: map[string]float64{"Chaos": 50}}}}
	run.f.mana.current = 36
	if total, light := run.damage(skill, false, 1, 0); total != 120 || light != 100 {
		t.Fatal(total, light)
	}
	run.f.mana.current = 35
	if total, light := run.damage(skill, true, 1, 0); total != 210 || light != 200 {
		t.Fatal(total, light)
	}
}
