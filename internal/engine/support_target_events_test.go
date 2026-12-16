package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestTargetMarkStopsAfterFreeze(t *testing.T) {
	w, m := breakerBuild(t)
	mark := build.Gem{ID: "Metadata/Items/Gem/SkillGemFreezingMark", Enabled: true, Level: 10}
	support := build.Gem{ID: "Metadata/Items/Gem/SupportGemSingleOutTwo", Enabled: true, Level: 1}
	w.Gems = append(w.Gems, gem{ID: mark.ID}, gem{ID: support.ID, Support: true})
	m.Groups = append(m.Groups, build.Group{Enabled: true, Gems: []build.Gem{mark, support}})
	// 266 * 1,4 дважды достаточно, но после заморозки между ударами
	// результат первых двух ударов составит лишь 372,4 + 266.
	m.Config["enemyArmour"] = build.ConfigValue{Value: "700"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"MarkedArmourBreakTakenPct": 40, "FirstArmourBreakSeconds": 1.68})
	m.Config["freezeRate"] = build.ConfigValue{Value: "1"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"FirstArmourBreakSeconds": 2.52})
}

func TestTargetMarkExpiry(t *testing.T) {
	m := freezingMark{expires: 3, armourBreak: 30}
	if m.breakFactor(2.99) != 1.3 || m.breakFactor(3) != 1 {
		t.Fatal(m)
	}
}

func TestTargetParrySharedBySkills(t *testing.T) {
	f := fight{parriedChance: 1}
	f.charges.pools[frenzy] = chargePool{limit: 3, duration: 20}
	g := damageGroup{}
	g.damage.Mods.Add("RetortFrenzy", modifier.Base, 1, "gem.1.2")
	second := g
	f.retort(&g, 0)
	if f.parriedChance != 1 {
		t.Fatal("Промах поглотил парирование")
	}
	f.retort(&g, 2)
	f.retort(&second, 1)
	if f.charges.pools[frenzy].gained != 1 || f.parriedChance != 0 || second.support.parriesConsumed > 0 {
		t.Fatal(f.charges.pools[frenzy])
	}
}

func TestTargetDazzleOnce(t *testing.T) {
	w, m := perforateModel(t)
	support := build.Gem{ID: "Metadata/Items/Gem/SupportGemDazzle", Enabled: true, Level: 1}
	w.Gems[1] = gem{ID: support.ID, Support: true}
	m.Groups[0].Gems[1] = support
	m.Config["hitChance"] = build.ConfigValue{Value: "0"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"FullDPS": 0, "ExpectedAttackHits": 0})
	m.Config["enemyDazed"] = build.ConfigValue{Value: "true"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"HitChance": 0, "ExpectedAttackHits": 1, "Group1DazesConsumed": 1})
	if r.Stats["FullDPS"] <= 0 {
		t.Fatal("Гарантированное попадание не учтено")
	}
}

func TestTargetGuaranteedCritical(t *testing.T) {
	d := native.SkillDamage{Stats: map[string]float64{"HitChance": 50, "CritChance": 5, "BaseAttackCritChance": 10, "CritBonus": 100, "AverageDamage": 105}}
	d.Target.HitsPerUse = 3
	hit := guaranteedHit(d)
	if d.Stats["HitChance"] != 50 || hit.ExpectedHits() != 2 || math.Abs(hit.Stats["AverageDamage"]-107.5) > 1e-8 {
		t.Fatal(d.Stats, hit.Stats)
	}
}

func TestTargetTotemCap(t *testing.T) {
	r := supportCase(t, "Greatwood", map[string]build.ConfigValue{"nearbyAlliedTotems": {Value: "7"}, "baseTotemLife": {Value: "1200"}})
	checkValues(t, r, map[string]float64{"TotemLifeRegenPerSecond": 60, "TotemAllyRadiusMetres": 4, "NearbyAlliedTotems": 5, "TotemLimit": 1})
	if r.Modifiers.Resolve("Damage", nil).Apply(100, modifier.Exact) != 150 {
		t.Fatal(r.Modifiers)
	}
	solo := supportCase(t, "GreatwoodTwo", map[string]build.ConfigValue{"summonedTotems": {Value: "25"}, "baseTotemLife": {Value: "1200"}})
	checkValues(t, solo, map[string]float64{"TotemMaximumLife": 1560, "TotemDamageMorePct": 0, "TotemLifeRegenPctPerSecond": 0})
}
