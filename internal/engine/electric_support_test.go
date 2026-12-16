package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestOverloadUsesPriorBuildup(t *testing.T) {
	for i, flag := range []string{"", "enemyMagic", "enemyRare", "enemyUnique"} {
		m := build.Model{Config: map[string]build.ConfigValue{flag: {Value: "true"}}}
		v := shockEvents{threshold: 100, primed: overloadThresholds[enemyRank(m)]}
		d := native.SkillDamage{Stats: map[string]float64{"LightningAverage": float64(40 + 10*i)}}
		d.Mods.Add("CanOverload", modifier.Base, 1, "test")
		v.hit(1, d, 1, 1)
		if v.count != 0 || v.amount != v.primed {
			t.Fatal(flag, v)
		}
		d.Stats = map[string]float64{"HitChance": 0}
		v.hit(2, d, 0, 1)
		if v.count != 0 {
			t.Fatal("Промах вызвал электризацию", flag)
		}
		d.Stats = map[string]float64{"PhysicalAverage": 5, "HitChance": 100}
		v.hit(3, d, 0, 1)
		if v.count != 1 || v.overloads != 1 || v.amount != 0 {
			t.Fatal(flag, v)
		}
	}
}

func TestJoltDurationAndCap(t *testing.T) {
	var j joltState
	j.start(1, 6.25, 5)
	j.advance(1.999)
	if j.stacks != 0 {
		t.Fatal(j)
	}
	j.advance(7.25)
	if j.stacks != 6 {
		t.Fatal(j)
	}
	j.start(8, 6.25, 5)
	j.advance(15)
	if j.stacks != 6 || j.gained != 6 {
		t.Fatal(j)
	}
	j.advance(20.5)
	if j.stacks != 0 {
		t.Fatal(j)
	}
}

func TestJoltConsumedEarly(t *testing.T) {
	v := shockEvents{expires: 6.25, uses: 1, interval: 3, next: 3}
	v.jolt.start(0, 6.25, 5)
	v.tryConsume(3)
	v.jolt.advance(6)
	if v.jolt.stacks != 3 || v.expires != 3 {
		t.Fatal(v)
	}
	d := native.SkillDamage{Stats: map[string]float64{"LightningAverage": 100, "FireAverage": 50}}
	d.Mods.Add("LightningTaken", modifier.Base, 5, "test")
	hit := v.jolt.apply(d)
	if hit.DirectHits() != 170 || d.DirectHits() != 155 {
		t.Fatal(hit.DirectHits(), d.DirectHits())
	}
	v.jolt.advance(9.25)
	if v.jolt.stacks != 0 {
		t.Fatal(v)
	}
}

func TestJoltGrenadeDamage(t *testing.T) {
	w, m := grenadeCase(t, "VoltaicGrenade")
	m.Config["electrocutionThreshold"] = build.ConfigValue{Value: "1"}
	base := modelResult(t, w, m)
	gemID := "Metadata/Items/Gems/SupportGemProlongedElectrocution"
	w.Gems = append(w.Gems, gem{ID: gemID, Support: true})
	m.Groups[0].Gems = append(m.Groups[0].Gems, build.Gem{ID: gemID, Level: 1, Enabled: true})
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"JoltPeak": 6, "JoltPeakLightningTakenPct": 30})
	if r.Stats["FullDPS"] <= base.Stats["FullDPS"] {
		t.Fatal(r.Issues)
	}
	assertDamageBins(t, r.CombatLog)
}
