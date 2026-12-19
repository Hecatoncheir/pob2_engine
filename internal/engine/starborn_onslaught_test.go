package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func starbornBuild(t *testing.T) (*Workbench, build.Model) {
	t.Helper()
	w, m := maceBuild(t)
	w.Items = append(w.Items, baseItem{Name: "Felled Greatclub", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{
		ID: "Metadata/Items/Weapons/TwoHandWeapons/TwoHandMaces/FourTwoHandMace1", Weapon: [4]int{10, 20, 625, 500},
	}})
	g := rotationGem("SkillGemStarbornOnslaught", 10)
	w.Gems = []gem{{ID: g.ID}}
	m.Groups[0].Gems = []build.Gem{g}
	m.Items[0].Raw = "Felled Greatclub"
	m.Level = 90
	m.Config = map[string]build.ConfigValue{
		"rotationSeconds": {Value: "4"}, "hitChance": {Value: "100"},
		"critChance": {Value: "0"}, "useEnemyArmour": {Value: "false"},
	}
	return w, m
}

func TestStarbornOnslaughtSpendsGloryOnOneImpact(t *testing.T) {
	w, m := starbornBuild(t)
	m.Config["initialGlory"] = build.ConfigValue{Value: "19"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group1GloryRequired": 20, "Group1Strikes": 0, "FullDPS": 0})
	m.Config["initialGlory"] = build.ConfigValue{Value: "20"}
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 116, "ConversionPct": 70, "Group1GlorySpent": 20,
		"Group1Strikes": 1, "Group1Followups": 0, "FullDPS": 17.0 / 4,
	})
	m.Groups[0].Gems[0].Level = 20
	m.Groups[0].Gems[0].Quality = 20
	m.Config["starbornExplosionHits"] = build.ConfigValue{Value: "1"}
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 166, "Group1Uses": 1, "Group1Strikes": 2, "Group1Followups": 1,
		"StarbornExplosionLimit": 24, "FullDPS": (25 + 47.85) / 4,
	})
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "2.2"}
	checkValues(t, modelResult(t, w, m), map[string]float64{
		"Group1Strikes": 1, "Group1Followups": 0, "FullDPS": 25 / 2.2,
	})
}

func TestStarbornOnslaughtRejectsOneHandedMace(t *testing.T) {
	w, m := starbornBuild(t)
	m.Items[0].Raw = "Wooden Club"
	r := modelResult(t, w, m)
	if _, ok := r.Stats["AttackDamagePct"]; ok {
		t.Fatal("Одноручная булава не подходит")
	}
}
