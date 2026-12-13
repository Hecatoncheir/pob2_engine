package engine

import (
	"math"
	"os"
	"strings"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestCharacterBonuses(t *testing.T) {
	w := newSession(t)
	if clientmeta.ClientBuild() != "27353744" || native.CurrentVersion() != "1.0.0" {
		t.Fatal("Проверьте параметры клиента и маршрут Монаха")
	}
	w.Items = []baseItem{{Name: "Lazuli Ring", Slots: []string{"Ring 1", "Ring 2"}}}
	data, err := os.ReadFile("../../testdata/native/bonus-gear.xml")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := build.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	r, err := w.Calculate(t.Context(), doc)
	if err != nil {
		t.Fatal(err)
	}
	// Ветвь 48198 даёт 35% к регенерации маны и 4% к передвижению.
	// Резерв не уменьшает базу регенерации. Атрибуты округляем до расчёта ресурсов.
	checkValues(t, r, map[string]float64{
		"Str": 7, "Dex": 23, "Int": 23, "Mana": 172, "ManaUnreserved": 152, "Life": 318,
		"ManaRegenPerSecond": (172*0.04 + 2) * 1.5, "LifeRegenPerSecond": 318 * 0.015 * 1.2,
		"Accuracy": math.Floor((24*6 + 23*6 + 30) * 1.1), "MovementSpeedPct": 4,
		"EnergyShield": 10, "EnergyShieldRechargePerSecond": 1.5, "EnergyShieldRechargeDelay": 3.2,
		"MinionAttackSpeedPct": 4, "MinionCastSpeedPct": 4, "MinionDamagePct": 8,
	})
	if treeWarnings(r) != 0 || !hasSource(r, "item.1.Ring 1.line.5") {
		t.Fatal(r.Issues, r.Modifiers)
	}
	checkWarning(t, r, "item.1.Ring 1.line.17")
}

func TestAttackScopeAndWeaponSwap(t *testing.T) {
	w, m := maceBuild(t)
	w.Items = append(w.Items, baseItem{Name: "Lazuli Ring", Slots: []string{"Ring 1"}})
	m.Slots["Ring 1"] = 3
	m.Items = append(m.Items, build.Item{ID: 3, Raw: "Lazuli Ring\n10% increased Attack Speed\n20% increased Physical Damage\n10% increased Critical Hit Chance"})
	m.Items[1].Raw += "\n30% increased Mana Regeneration Rate"
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"MinionDamagePct": 0, "ManaRegenRatePct": 0, "CritChance": 5.5, "WeaponPhysicalMax": 10, "AverageDamage": 8 * 1.2 * .86 * 1.055, "Speed": 1.1 / .79})
	m.WeaponSet = 2
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"CritChance": 6.6, "WeaponPhysicalMax": 36, "ManaRegenRatePct": 30, "AverageDamage": 27 * 1.2 * .86 * 1.066})
	if !hasSource(r, "item.2.Weapon 1 Swap.line.7") {
		t.Fatal(r.Modifiers)
	}
}

func TestMinionAndProjectileScope(t *testing.T) {
	w := modifierBuild(t)
	m, err := w.doc.Model()
	if err != nil {
		t.Fatal(err)
	}
	delete(m.Config, "customMods")
	before := modelResult(t, w, m)
	m.Config["customMods"] = build.ConfigValue{Value: "Minions deal 90% increased Damage\nMinions have 4% increased Attack and Cast Speed\n20% increased Projectile Speed\n40% increased Elemental Damage with Attacks\n20% increased Damage over Time"}
	after := modelResult(t, w, m)
	checkValues(t, after, map[string]float64{"HitDPS": before.Stats["HitDPS"], "Speed": before.Stats["Speed"], "MinionDamagePct": 90, "MinionAttackSpeedPct": 4, "MinionCastSpeedPct": 4, "ProjectileSpeedPct": 20})
	if lines := statDifferences(before.Stats, after.Stats); !strings.Contains(strings.Join(lines, " "), "Урон приспешников, %  +90") {
		t.Fatal(lines)
	}
}

func TestSkillTiming(t *testing.T) {
	r := calculation.Result{Stats: map[string]float64{"BaseCooldown": 2, "BaseDuration": 4}}
	addTextModifiers("25% increased Cooldown Recovery Rate\n10% reduced Skill Effect Duration", "config", &r)
	applyTiming(&r)
	checkValues(t, r, map[string]float64{"Cooldown": 1.6, "Duration": 3.6, "BaseCooldown": 2, "BaseDuration": 4})
	r = calculation.Result{Stats: map[string]float64{"BaseCooldown": 1}}
	r.Modifiers.Add("CooldownRecovery", modifier.Increase, -100, "config")
	applyTiming(&r)
	checkWarning(t, r, "Cooldown")
}

func TestAccessoryDefence(t *testing.T) {
	w := modifierBuild(t)
	w.Items = append(w.Items, baseItem{Name: "Lazuli Ring", Slots: []string{"Ring 1", "Ring 2"}})
	m := build.Model{Class: "Warrior", Level: 30, WeaponSet: 1,
		Items: []build.Item{{ID: 1, Raw: "Brimmed Helm\n+4 to Armour\n50% increased Armour"},
			{ID: 2, Raw: "Lazuli Ring\n+5 к броне\n20% повышение брони"}},
		Slots: map[string]int{"Helmet": 1, "Ring 1": 2}}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"ArmourBase": 50, "Armour": 60})
	if !hasSource(r, "item.2.Ring 1.line.3") {
		t.Fatal(r.Modifiers)
	}
}

func TestElementalAttackBonus(t *testing.T) {
	var r calculation.Result
	addTextModifiers("25% increased Elemental Damage with Attacks", "config", &r)
	r.Modifiers.Add("DamageMin", modifier.Base, 10, "test")
	r.Modifiers.Add("DamageMax", modifier.Base, 10, "test")
	r.Modifiers.Add("Seconds", modifier.Base, 1, "test")
	for _, sample := range []struct {
		kind, element string
		expected      float64
	}{
		{"projectileAttack", "lightning", 12.5}, {"melee", "physical", 10}, {"projectileSpell", "cold", 10},
	} {
		hit, err := native.Estimate(sample.kind, sample.element, r.Modifiers)
		if err != nil || hit.Average != sample.expected {
			t.Fatal(sample, hit, err)
		}
	}
}
