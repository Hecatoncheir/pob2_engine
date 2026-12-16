package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func testChild(t *testing.T, name string) *childAttack {
	t.Helper()
	g := damageGroup{index: 1, damage: native.SkillDamage{
		Stats: map[string]float64{"WeaponPhysicalMin": 15, "WeaponPhysicalMax": 25, "HitChance": 100, "EffectiveGemLevel": 10},
	}}
	mods := &g.damage.Mods
	mods.Add("DamageMin.physical", modifier.Base, 15, "weapon.test")
	mods.Add("DamageMax.physical", modifier.Base, 25, "weapon.test")
	mods.Add("Damage.attack", modifier.More, 900, "gem.1.1.original")
	mods.Add("CritChance", modifier.Base, 5, "weapon.test")
	mods.Add("CritBonus", modifier.Base, 100, "base")
	gems := []build.Gem{{Level: 1}, {ID: name, Level: 1, Enabled: true}}
	child := g.newChild(gems, 1, false)
	if child == nil {
		t.Fatalf("Нет связанной атаки для %s", name)
	}
	if g.damage.Stats["WeaponPhysicalMax"] != 25 || g.bonus("SupportImpales") > 0 {
		t.Fatal("Поддержка изменила исходную атаку")
	}
	return child
}

func TestSupportChildBase(t *testing.T) {
	blade := testChild(t, "Metadata/Items/Gems/SupportGemImpalingBladeThree")
	checkValues(t, calculation.Result{Stats: blade.hit.damage.Stats}, map[string]float64{
		"AverageDamage": 20 * 2.11 * 1.05, "Cooldown": 5, "SupportLevel": 10,
	})
	if blade.hit.bonus("SupportImpales") != 3 {
		t.Fatal(blade.hit.damage.Mods)
	}
	fire := testChild(t, "Metadata/Items/Gems/SupportGemFanTheFlames")
	checkValues(t, calculation.Result{Stats: fire.hit.damage.Stats}, map[string]float64{
		"PhysicalAverage": 0, "FireAverage": (76 + 114) * .5 * .89, "CritChance": 0, "Cooldown": .1, "StoredUses": 5,
	})
	if fire.hit.bonus("CannotIgnite") != 1 {
		t.Fatal(fire.hit.damage.Mods)
	}
}

func TestSupportChildRechargeAndDelay(t *testing.T) {
	v := testChild(t, "Metadata/Items/Gems/SupportGemGouge")
	f := fight{seconds: 2}
	v.trigger(&f, 8)
	if v.casts != 5 || len(f.attacks) != 5 || f.attacks[0].at != 1.5 {
		t.Fatal(v.casts, f.attacks)
	}
	f.now = .19
	v.trigger(&f, 1)
	f.releaseAttacks(true)
	if v.casts != 5 || v.hit.strikes != 0 {
		t.Fatal("Преждевременная перезарядка или детонация")
	}
	f.now = .2
	v.trigger(&f, 2)
	if v.casts != 6 || len(f.attacks) != 6 {
		t.Fatal(v.casts, len(f.attacks))
	}
	f.now = .6
	v.trigger(&f, 1)
	if v.casts != 7 || len(f.attacks) != 6 {
		t.Fatal("Урон после конца боя попал в очередь")
	}
}

func TestSupportChildRequiresIgnitedHit(t *testing.T) {
	v := testChild(t, "Metadata/Items/Gem/SupportGemVolcanicEruption")
	f := fight{seconds: 5}
	f.hazards.trackIgnition = true
	g := damageGroup{children: []*childAttack{v}, damage: native.SkillDamage{Stats: map[string]float64{"HitChance": 100}}}
	prior := f.burnBeforeHit(&g)
	f.hazards.burns = []burnWindow{{1, 1}}
	f.childHits(&g, prior, 0)
	g.damage.Stats["HitChance"] = 0
	f.childHits(&g, f.burnBeforeHit(&g), 0)
	if v.casts != 0 {
		t.Fatal("Промах или поджог от того же удара вызвал извержение")
	}
	g.damage.Stats["HitChance"] = 100
	for _, f.now = range []float64{.1, .2, .5, 1} {
		f.childHits(&g, f.burnBeforeHit(&g), 0)
	}
	if v.casts != 2 || v.hit.strikes != 2 {
		t.Fatal(v.casts, v.hit.strikes)
	}
}

func TestSupportChildTimeline(t *testing.T) {
	w, m := perforateModel(t)
	support := build.Gem{ID: "Metadata/Items/Gems/SupportGemImpalingBladeTwo", Level: 1, Enabled: true}
	w.Gems[1] = gem{ID: support.ID, Support: true}
	m.Groups[0].Gems[1] = support
	r := modelResult(t, w, m)
	s := r.Stats
	checkValues(t, r, map[string]float64{"Group1TriggeredImpalingBladePlayerTwoStrikes": 2, "DPSGroups": 1, "ImpalesApplied": 2})
	if s["TriggeredDPS"] <= 0 || s["FullDPS"] != s["Group1DPS"] {
		t.Fatal(s["FullDPS"], s["TriggeredDPS"])
	}
	assertDamageBins(t, r.CombatLog)
	var sum float64
	for _, v := range r.CombatLog.Bins {
		sum += v
	}
	if math.Abs(sum-s["FullDPS"]*10) > 1e-6 {
		t.Fatal(sum, s["FullDPS"])
	}
	m.Groups[0].Gems[1].Enabled = false
	off := modelResult(t, w, m)
	if off.Stats["TriggeredDPS"] != 0 || off.Stats["ImpalesApplied"] != 0 {
		t.Fatal("Выключенная поддержка сработала")
	}
}

func TestTimelineSeparateTriggeredDamage(t *testing.T) {
	f := fight{seconds: 2}
	r := calculation.Result{Stats: map[string]float64{"FullDPS": 125}}
	profiles := map[combatKey]damageProfile{}
	for i, typ := range []string{"Physical", "Fire"} {
		amount := []float64{100, 25}[i]
		g := damageGroup{id: typ, index: 1, automatic: i > 0}
		f.now = float64(i) + .5
		f.recordStrike(&g, 1)
		p := damageProfile{totalDPS: amount, impactDPS: amount}
		p.direct.Add(typ, amount)
		profiles[combatKey{1, typ}] = p
	}
	f.finishLog(&r, false, profiles)
	assertDamageBins(t, r.CombatLog)
	bins := r.CombatLog.DamageByType
	if bins[0]["Physical"] != 200 || bins[1]["Fire"] != 50 || bins[0]["Fire"] != 0 || bins[1]["Physical"] != 0 {
		t.Fatal(bins)
	}
}
