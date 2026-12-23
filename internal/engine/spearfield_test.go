package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func spearfieldBuild(t *testing.T) (*Workbench, build.Model) {
	t.Helper()
	w, m := maceBuild(t)
	w.Items = append(w.Items, baseItem{Name: "Hardwood Spear", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{
		ID: "Metadata/Items/Weapons/OneHandWeapons/OneHandSpears/FourSpear1", Weapon: [4]int{5, 9, 625, 500},
	}})
	m.Items[0].Raw = "Hardwood Spear"
	skill := rotationGem("SkillGemSpearfield", 10)
	w.Gems = []gem{{ID: skill.ID}}
	m.Groups[0].Gems = []build.Gem{skill}
	m.Level = 90
	m.Config = map[string]build.ConfigValue{
		"critChance": {Value: "0"}, "hitChance": {Value: "100"},
		"useEnemyArmour": {Value: "false"}, "rotationSeconds": {Value: "1.5"},
	}
	return w, m
}

func TestSpearfieldHazardDamage(t *testing.T) {
	w, m := spearfieldBuild(t)
	m.Config["hazardsCrossed"] = build.ConfigValue{Value: "1"}
	m.Config["hazardDelay"] = build.ConfigValue{Value: "0.5"}
	// GrantedEffectStatSetsPerLevel 27615557: 103% и 204%.
	// Диапазон 5–9 после округления даёт 5–9 и 10–18 соответственно.
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"AttackDamagePct": 103, "Group1Strikes": 1, "FullDPS": 7 / 1.5})
	m.Groups[0].Gems[0].Level = 20
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"AttackDamagePct": 204, "Group1Strikes": 1, "FullDPS": 14 / 1.5})
}

func TestSpearfieldNeedsContact(t *testing.T) {
	w, m := spearfieldBuild(t)
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group1Uses": 1, "Group1Strikes": 0, "FullDPS": 0})
	m.Config["hazardsCrossed"] = build.ConfigValue{Value: "1"}
	m.Config["hazardDelay"] = build.ConfigValue{Value: "0.49"}
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group1Strikes": 1, "FullDPS": 7 * 0.2 / 1.5})
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "12"}
	m.Config["hazardDelay"] = build.ConfigValue{Value: "10"}
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group1Strikes": 0, "FullDPS": 0})
}

func TestSpearfieldRequiresSpear(t *testing.T) {
	w, m := spearfieldBuild(t)
	m.Items[0].Raw = "Wooden Club"
	r := modelResult(t, w, m)
	if _, ok := r.Stats["AttackDamagePct"]; ok {
		t.Fatal("Постановка копий с булавой не должна давать урон", r.Stats)
	}
}

func TestSpearfieldContactsAndRearm(t *testing.T) {
	w, m := spearfieldBuild(t)
	m.Config["hazardsCrossed"] = build.ConfigValue{Value: "10"}
	m.Config["hazardDelay"] = build.ConfigValue{Value: "0.2"}
	m.Config["trapRearms"] = build.ConfigValue{Value: "1"}
	m.Groups[0].Gems[0].Quality = 20
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group1Strikes": 11, "FieldRearms": 1})
	if v := r.Stats["FieldMaimSeconds"]; v <= 0 || v >= 1.5 {
		t.Fatal(v)
	}
}

func TestFieldSpearsOffPath(t *testing.T) {
	w, m := spearfieldBuild(t)
	m.Config["hazardsCrossed"] = build.ConfigValue{Value: "1"}
	m.Config["fieldSpearsPlaced"] = build.ConfigValue{Value: "36"}
	m.Config["hazardDelay"] = build.ConfigValue{Value: "1.2"}
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "2.4"}
	// После двух постановок из 72 копий остаются последние 70.
	first := modelResult(t, w, m)
	checkValues(t, first, map[string]float64{"FieldSpearsPlaced": 72, "FieldSpearsReplaced": 2, "Group1Strikes": 0})
	m.Config["fieldSpearsBeforePath"] = build.ConfigValue{Value: "2"}
	third := modelResult(t, w, m)
	checkValues(t, third, map[string]float64{"FieldSpearsPlaced": 72, "FieldSpearsReplaced": 2, "Group1Strikes": 1})
}
