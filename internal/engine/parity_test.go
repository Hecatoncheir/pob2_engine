package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestExtraDamageUsesOriginalRange(t *testing.T) {
	r := calculation.Result{Stats: map[string]float64{"AttackDamagePct": 100}}
	addRange(&r, "physical", weaponStats{Min: 100, Max: 100}, 1, "test")
	r.Modifiers.Add("Seconds", modifier.Base, 1, "test")
	r.Modifiers.Add("GainCold", modifier.Base, 20, "test")
	r.Modifiers.Add("Damage.cold", modifier.Increase, 50, "test")
	r.Modifiers.Add("ExtraLightning", modifier.Base, 10, "test")
	r.Modifiers.Add("PhysicalAsExtraChaos", modifier.Base, 5, "test")
	r.Modifiers.Add("Damage.attackPhysical", modifier.Increase, 12, "test")
	count := len(r.Modifiers)
	for range 2 {
		hit, err := combinedHit(&r, "projectileAttack", "physical")
		if err != nil || hit.Average != 157 || len(r.Modifiers) != count {
			t.Fatalf("Средний урон и исходные диапазоны %v %v %v", hit, r.Stats, err)
		}
	}
}

func TestProjectileChoiceAndDistance(t *testing.T) {
	m := build.Model{MainGroup: 1, Groups: []build.Group{{Enabled: true, Gems: []build.Gem{{ID: "Metadata/Items/Gem/SkillGemFireball", Enabled: true, StatSet: 1}}}}, Config: map[string]build.ConfigValue{}}
	r := calculation.Result{Stats: map[string]float64{}}
	if spellKind(m, &r) != "projectileSpell" {
		t.Fatal("Нет признака снаряда из данных клиента")
	}
	m.Config["projectileSpell"] = build.ConfigValue{Value: "false"}
	if spellKind(m, &r) != "spell" {
		t.Fatal("Не учтён ручной выбор")
	}
	r.Modifiers = modifier.Additional("Projectiles deal 15% increased Damage with Hits against Enemies within 2m", "tree")
	m.Config["enemyDistance"] = build.ConfigValue{Value: "2.01"}
	closeProjectile(m, &r, "projectileSpell")
	m.Config["enemyDistance"] = build.ConfigValue{Value: "2"}
	closeProjectile(m, &r, "spell")
	closeProjectile(m, &r, "projectileSpell")
	if r.Modifiers.Resolve("Damage", native.HitScope("projectileSpell", "fire")).Increased != 15 {
		t.Fatal(r.Modifiers)
	}
}

func TestQualityOnActiveSetOnly(t *testing.T) {
	m := build.Model{Class: "Mercenary", AscendancyID: 3, WeaponSet: 1, Nodes: []int{55582, 34882},
		PassiveAllocations: map[string]build.TreeAllocationMode{"34882": build.AllocationWeaponSet2},
		Groups:             []build.Group{{Enabled: true, Gems: []build.Gem{{Enabled: true, Quality: 10}, {Enabled: true, Quality: 12}}}}}
	r := calculation.Result{Stats: map[string]float64{}}
	first := withSkillQuality(m, &r)
	m.WeaponSet = 2
	second := withSkillQuality(m, &r)
	if first.Groups[0].Gems[0].Quality != 12 || second.Groups[0].Gems[0].Quality != 14 || m.Groups[0].Gems[0].Quality != 10 || second.Groups[0].Gems[1].Quality != 12 {
		t.Fatal(first.Groups, second.Groups, m.Groups)
	}
}

func TestMoteCountsRespectRequirementsAndOverrides(t *testing.T) {
	m := build.Model{Groups: []build.Group{
		{Enabled: true, Gems: []build.Gem{{ID: "Metadata/Items/Gems/SkillGemArc", Enabled: true}, {ID: "Metadata/Items/Gems/SkillGemFrostbolt"}}},
		{Enabled: true, Gems: []build.Gem{{ID: "Metadata/Items/Gems/SkillGemIceStrike", Enabled: true}}},
		{Gems: []build.Gem{{ID: "Metadata/Items/Gems/SkillGemArc", Enabled: true}}},
	}, Config: map[string]build.ConfigValue{"dexterityMotes": {Value: "1"}, "strengthMotes": {Value: "4"}}}
	r := calculation.Result{Stats: map[string]float64{}}
	addMotes(m, &r)
	if r.Stats["IntelligenceMotes"] != 6 || r.Stats["StrengthMotes"] != 0 || r.Stats["DexterityMotesMax"] != 4 || r.Stats["DexterityMotes"] != 1 || len(messages(r.Issues)) != 1 {
		t.Fatal(r.Stats, r.Issues)
	}
	if r.Modifiers.Resolve("Armour", nil).Increased <= 0 || r.Modifiers.Resolve("Life", nil).Increased != 0 {
		t.Fatal(r.Modifiers)
	}
}

func TestBombWindowAndDirectDamage(t *testing.T) {
	target := native.Target{Resist: map[string]float64{"Cold": 50}}
	s := map[string]float64{"HitDPS": 200, "ColdAverage": 100, "HitChance": 80, "UsesPerSecond": 2}
	g := damageGroup{damage: native.SkillDamage{Target: target, Stats: s}}
	r := calculation.Result{Stats: s}
	g.selectedDPS(&r)
	if s["DamagePerAttempt"] != 40 || s["DirectHitDPS"] != 80 {
		t.Fatal(s)
	}
	bomb := damageGroup{damage: native.SkillDamage{Stats: map[string]float64{"BombExposurePct": 30, "BombExposureSeconds": 4}}}
	var w bombWindow
	w.start(&bomb, 1)
	during := g
	w.apply(&during, 4.99)
	during.selectedDPS(&r)
	if s["DirectHitDPS"] != 128 || target.Resist["Cold"] != 50 {
		t.Fatal(s, target)
	}
	w.apply(&g, 5)
	g.selectedDPS(&r)
	if s["DirectHitDPS"] != 80 {
		t.Fatal(s)
	}
}

func TestPreviousRevisionUsesSameGGGSource(t *testing.T) {
	if !sameSource(formulaRevision("33")) || formulaRevision("33") == revision() {
		t.Fatal("Не различаются версии формул при одинаковом клиенте")
	}
}
