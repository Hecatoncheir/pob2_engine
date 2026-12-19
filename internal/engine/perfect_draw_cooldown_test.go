package engine

import (
	"strings"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func TestPerfectDrawConditionalCooldown(t *testing.T) {
	w, m := maceBuild(t)
	const id = "Metadata/Items/Gems/SkillGemPerfectDraw"
	w.Gems = []gem{{ID: id}}
	m.Groups = []build.Group{boltGroup(id)}
	m.Groups[0].Gems[0].Level = 10
	for _, tc := range []struct {
		quality  int
		perfect  bool
		cooldown float64
	}{
		{0, false, 8}, {20, false, 8.0 / 1.2}, {0, true, 0}, {20, true, 0},
	} {
		m.Groups[0].Gems[0].Quality = tc.quality
		m.Config["perfectTiming"] = build.ConfigValue{Value: "false"}
		if tc.perfect {
			m.Config["perfectTiming"] = build.ConfigValue{Value: "true"}
		}
		r := modelResult(t, w, m)
		checkValues(t, r, map[string]float64{"BaseCooldown": 8, "Cooldown": tc.cooldown, "SkillRadius": 16})
	}
}

func TestPerfectDrawSlashRange(t *testing.T) {
	w, m := maceBuild(t)
	const id = "Metadata/Items/Gems/SkillGemPerfectDraw"
	w.Gems = []gem{{ID: id}}
	m.Groups = []build.Group{boltGroup(id)}
	m.Groups[0].Gems[0].Level = 10
	plain := modelResult(t, w, m)
	if _, ok := plain.Stats["ActionMeleeRangeBonus"]; ok {
		t.Fatal("Прибавка дальности рассечения ошибочно применена к рывку")
	}
	m.Groups[0].Gems[0].StatSet = 2
	slash := modelResult(t, w, m)
	// melee_range_+ = 10 единиц клиента, одна единица равна 0,1 м.
	value, ok := slash.Stats["ActionMeleeRangeBonus"]
	if !ok || value != 1 {
		t.Fatalf("Дальность рассечения = %v м, наличие = %v; ожидался 1 м", value, ok)
	}
}

func TestPerfectDrawLifeCost(t *testing.T) {
	w, m := maceBuild(t)
	const id = "Metadata/Items/Gems/SkillGemPerfectDraw"
	w.Gems = []gem{{ID: id}}
	m.Groups = []build.Group{boltGroup(id)}
	m.Groups[0].Gems[0].Level = 20
	plain := modelResult(t, w, m)
	// GrantedEffectStatSetsPerLevel: Life = 7 на 20-м уровне.
	checkValues(t, plain, map[string]float64{"BaseLifeCost": 7, "LifeCost": 7})
	m.Groups[0].Gems = append(m.Groups[0].Gems, build.Gem{ID: "Metadata/Items/Gem/SupportGemHeft", Level: 1, Enabled: true})
	// Множитель поддержки 120%: floor(7 * 1,2) = 8.
	checkValues(t, modelResult(t, w, m), map[string]float64{"BaseLifeCost": 7, "LifeCost": 8})
	m.Config["customMods"] = build.ConfigValue{Value: "100% increased Mana Cost of Skills"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"BaseLifeCost": 7, "LifeCost": 8})
	m.Config["customMods"] = build.ConfigValue{Value: "100% increased Cost Efficiency of Attacks"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"BaseLifeCost": 7, "LifeCost": 4})
	delete(m.Config, "customMods")
	m.Groups[0].Gems[0].Level = 1
	m.Groups[0].Gems = m.Groups[0].Gems[:1]
	checkValues(t, modelResult(t, w, m), map[string]float64{"BaseLifeCost": 1, "LifeCost": 1})
	m.Groups[0].Gems = append(m.Groups[0].Gems, build.Gem{ID: "Metadata/Items/Gem/SupportGemUnknown", Level: 1, Enabled: true})
	unknown := modelResult(t, w, m)
	if unknown.Stats["LifeCostUnknown"] != 1 {
		t.Fatal("Не отмечена неизвестная стоимость поддержки")
	}
	if _, ok := unknown.Stats["LifeCost"]; ok {
		t.Fatal("Итоговая стоимость указана при неизвестном множителе")
	}
}

func TestNativeLifeCostModifiers(t *testing.T) {
	r := calculation.Result{Stats: map[string]float64{"BaseLifeCost": 20}}
	r.Modifiers.Add("LifeCostSupport", modifier.More, 20, "support")
	r.Modifiers.Add("SkillCost", modifier.More, -20, "support")
	r.Modifiers.Add("CostEfficiency", modifier.Increase, 50, "tree")
	r.Modifiers.Add("SkillLifeCost", modifier.More, 25, "support")
	r.Modifiers.Add("ManaCost", modifier.More, 100, "item")
	applyNativeLifeCost(&r)
	// 20 * 1,2 * 0,8 / 1,5 * 1,25 = 16 ед. здоровья.
	checkValues(t, r, map[string]float64{"LifeCost": 16})
	empty := calculation.Result{Stats: map[string]float64{}}
	applyNativeLifeCost(&empty)
	if _, ok := empty.Stats["LifeCost"]; ok {
		t.Fatal("Появилась стоимость жизни у умения без такой стоимости")
	}
}

func TestBloodRageNativeLifeCost(t *testing.T) {
	r := ritualModel(t, "BloodRage", "", map[string]string{"currentRage": "25"})
	// На 10-м уровне BloodRagePlayer расходует 14 единиц жизни за применение.
	checkValues(t, r, map[string]float64{"BaseLifeCost": 14, "LifeCost": 14, "Group1Uses": 1, "RotationLifeSpent": 14})
}

func TestPerfectDrawRequiresSword(t *testing.T) {
	w, m := perforateModel(t)
	const id = "Metadata/Items/Gems/SkillGemPerfectDraw"
	w.Gems = []gem{{ID: id}}
	m.Groups = []build.Group{boltGroup(id)}
	w.Items = append(w.Items, baseItem{Name: "Wooden Club", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{ID: "Metadata/Items/Weapons/OneHandWeapons/OneHandMaces/FourOneHandMace1", Weapon: [4]int{6, 10, 690, 500}}})
	hasWeaponIssue := func(r calculation.Result) bool {
		for _, issue := range r.Issues {
			if strings.Contains(issue.Message, "требуется меч") {
				return true
			}
		}
		return false
	}
	if hasWeaponIssue(modelResult(t, w, m)) {
		t.Fatal("Двуручный меч должен удовлетворять требованию")
	}
	w.Items = append(w.Items, baseItem{Name: "Shortsword", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{ID: "Metadata/Items/Weapons/OneHandWeapons/OneHandSwords/FourOneHandSword1", Weapon: [4]int{10, 10, 650, 500}}})
	m.Items = append(m.Items, build.Item{ID: 2, Raw: "Shortsword"})
	m.Slots["Weapon 1 Swap"] = 2
	m.WeaponSet = 2
	if hasWeaponIssue(modelResult(t, w, m)) {
		t.Fatal("Одноручный меч в выбранном комплекте должен удовлетворять требованию")
	}
	m.WeaponSet = 1
	m.Items[0].Raw = "Wooden Club"
	if !hasWeaponIssue(modelResult(t, w, m)) {
		t.Fatal("Булава не должна удовлетворять требованию меча")
	}
	delete(m.Slots, "Weapon 1")
	if !hasWeaponIssue(modelResult(t, w, m)) {
		t.Fatal("Отсутствие меча должно быть отмечено")
	}
}

func TestDrawDashAndSlash(t *testing.T) {
	w, m := perforateModel(t)
	const id = "Metadata/Items/Gems/SkillGemPerfectDraw"
	w.Gems = []gem{{ID: id}}
	m.Groups = []build.Group{boltGroup(id)}
	m.Groups[0].Gems[0].Level = 10
	m.Groups[0].Gems[0].Quality = 0
	m.Config["supportChannelSeconds"] = build.ConfigValue{Value: "0.1"}
	plain := modelResult(t, w, m)
	checkValues(t, plain, map[string]float64{"AttackDamagePct": 277, "ChannelHeldSeconds": .3, "ChannelEndSeconds": .915, "Cooldown": 8})
	m.Config["perfectTiming"] = build.ConfigValue{Value: "true"}
	perfect := modelResult(t, w, m)
	if a, b := plain.Stats["FullHitDPS"], perfect.Stats["FullHitDPS"]; a <= 0 || b <= a {
		t.Fatal(a, b, perfect.Issues)
	}
	m.Groups[0].Gems[0].StatSet = 2
	m.Config["supportChannelSeconds"] = build.ConfigValue{Value: "5"}
	slash := modelResult(t, w, m)
	checkValues(t, slash, map[string]float64{"AttackDamagePct": 554, "ChannelHeldSeconds": 2.5, "Cooldown": 0})
	delete(m.Config, "perfectTiming")
	if v := modelResult(t, w, m).Stats["FullHitDPS"]; v != 0 {
		t.Fatal("Рассечение без идеального выпуска", v)
	}
}
