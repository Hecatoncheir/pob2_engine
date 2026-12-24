package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestAffinityRulesCoverClient(t *testing.T) {
	tiers := [4]int{}
	seen := map[[2]int]bool{}
	stats := map[string]bool{}
	steps := 0
	for _, v := range clientmeta.Affinities() {
		key := [2]int{v.Tier, v.Index}
		if seen[key] || len(v.Bonuses) != v.Tier*2+1 {
			t.Fatalf("повтор или неверное число ступеней %s", v.Name)
		}
		seen[key] = true
		tiers[v.Tier]++
		for _, b := range v.Bonuses {
			rule, ok := affinityRules[b.Stat]
			if !ok || rule.stats == "" || rule.factor == 0 {
				t.Errorf("нет расчёта %s", b.Stat)
			}
			stats[b.Stat] = true
			steps++
		}
	}
	if tiers != [4]int{0, 19, 59, 19} || steps != 485 || len(stats) != 317 || len(affinityRules) != 317 {
		t.Fatalf("ступени %v, всего %d, параметров %d", tiers, steps, len(stats))
	}
}

func TestAffinityItemScope(t *testing.T) {
	e := equipment{name: paleSovereignRU, rarity: "УНИКАЛЬНЫЙ", definition: baseItem{ID: "Metadata/Items/Jewels/JewelDiamond"},
		unknown: []unsupportedLine{
			{Line: "Дарует Lesser Molten Affinity"},
			{Line: "Grants Lesser Glacial Affinity"},
			{Line: "Grants Moderate Molten Affinity"},
			{Line: "Grants Greater Molten Affinity"},
			{Line: "Grants Unknown Affinity"},
		}}
	other := e
	other.name = "Другой самоцвет"
	other.readAffinities()
	if len(other.affinities) != 0 {
		t.Fatal("неверный уникальный предмет")
	}
	e.readAffinities()
	if len(e.affinities) != 3 || len(e.unknown) != 2 {
		t.Fatalf("повтор и неизвестное свойство должны остаться в предупреждениях %v", e.unknown)
	}
	for _, slot := range []string{"Socket 28544", "Charm 1", "Flask 1", "Skill 1"} {
		if affinityEquipment(slot) {
			t.Fatal(slot)
		}
	}
	tags := affinityTags("Rarity: RARE\n+10 to maximum Life\nGold Ring\n+20% to Fire Resistance\n+30% to Fire Resistance", 3)
	if !tags["fire"] || !tags["resistance"] || tags["life"] {
		t.Fatal(tags)
	}
}

func TestAffinityConditionalArmour(t *testing.T) {
	m := build.Model{Slots: map[string]int{"Helmet": 1, "Body Armour": 2}}
	r := calculation.Result{Stats: map[string]float64{"AffinitySteps": 1}}
	r.Modifiers.Add("HelmetItemES", modifier.Base, 20, "helmet")
	r.Modifiers.Add("BodyBaseEnergyShield", modifier.Base, 50, "body")
	if !allAffinityArmour(m, &r, "EnergyShield") || allAffinityArmour(m, &r, "Evasion") {
		t.Fatal("неверный тип защиты")
	}
	m.Slots["Boots"] = 3
	if allAffinityArmour(m, &r, "EnergyShield") {
		t.Fatal("ботинки без щита")
	}
	rule := affinityRules["defend_with_%_armour_while_on_low_life"]
	plan := affinityPlan{{rule, 150, "test"}}
	plan.apply(m, &r, native.Conditions{})
	if r.Modifiers.Resolve("DefendArmourPct", nil).Known {
		t.Fatal("условие не выполнено")
	}
	plan.apply(m, &r, native.Conditions{"lowLife": true})
	if r.Modifiers.Resolve("DefendArmourPct", nil).Base != 150 {
		t.Fatal("не сработала защита")
	}
}

func TestAffinityArmourGuardAndLowLife(t *testing.T) {
	r := calculation.Result{Stats: map[string]float64{"AffinitySteps": 7, "Life": 1000, "AffinityBonus.LifeOnLowLife": 100, "FireResist": 50, "ColdResist": 49, "LightningResist": -15}}
	for name, value := range map[string]float64{"BodyBaseArmour": 750, "HelmetItemArmour": 250, "GuardFromArmour": 6, "ArmourPerMissingResist": 20} {
		r.Modifiers.Add(name, modifier.Base, value, "test")
	}
	affinityDerived(build.Model{}, &r)
	s := r.Stats
	if s["ArmourGuard"] != 60 || r.Modifiers.Resolve("ElementalArmour", nil).Base != 40 {
		t.Fatal(s)
	}
	p := defenceSeries{life: 300}
	if p.armourGuardHit(80, s) != 20 || p.armourGuardHit(20, s) != 20 {
		t.Fatal("защита была израсходована")
	}
	p.affinityLowLife(500, s)
	p.at = 8
	if p.armourGuardHit(60, s) != 0 {
		t.Fatal("защита не обновилась")
	}
	p.affinityLowLife(450, s)
	p.at = 30
	p.affinityLowLife(300, s)
	if len(p.recoup) != 1 {
		t.Fatal("повторное срабатывание без перехода через порог")
	}
	p.affinityLowLife(450, s)
	if len(p.recoup) != 2 {
		t.Fatal("не закончилось восстановление")
	}
}

func TestAffinityRotation(t *testing.T) {
	f := fight{}
	s := map[string]float64{"AffinitySteps": 7, "AffinityBonus.FreeSpellInterval": 7, "AffinityBonus.ArcaneSurgeManaSpend": 100, "Mana": 100}
	f.passive.stats = s
	g := damageGroup{id: "Metadata/Items/Gem/SkillGemFireball", automatic: true}
	if f.freeAffinitySpell(&g) {
		t.Fatal("автоматическое применение")
	}
	g.automatic = false
	if !f.freeAffinitySpell(&g) {
		t.Fatal("первое применение")
	}
	f.paidAffinity(&g, 0, true)
	f.now = 6.9
	if f.freeAffinitySpell(&g) {
		t.Fatal("не закончился интервал")
	}
	f.paidAffinity(&g, 60, false)
	f.paidAffinity(&g, 45, false)
	f.now = 7
	if !f.freeAffinitySpell(&g) || s["AffinitySurges"] != 1 || f.passive.affinity.spent < 5 {
		t.Fatal(s)
	}
}
