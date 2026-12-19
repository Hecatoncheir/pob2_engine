package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func worldcutterBuild(t *testing.T) (*Workbench, build.Model) {
	t.Helper()
	w, m := maceBuild(t)
	w.Items = append(w.Items, baseItem{Name: "Test Greatsword", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{
		ID: "Metadata/Items/Weapons/TwoHandWeapons/TwoHandSwords/FourTwoHandSword3", Weapon: [4]int{15, 25, 800, 500},
	}})
	g := rotationGem("SkillGemWorldcutter", 10)
	w.Gems = []gem{{ID: g.ID}}
	m.Groups[0].Gems = []build.Gem{g}
	m.Items[0].Raw = "Test Greatsword"
	m.Level = 90
	m.Config["hitChance"] = build.ConfigValue{Value: "100"}
	m.Config["critChance"] = build.ConfigValue{Value: "0"}
	return w, m
}

func TestWorldcutterAdditionalStages(t *testing.T) {
	w, m := worldcutterBuild(t)
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 158, "AverageDamage": 32, "AttackSeconds": 2.666, "BaseManaCost": 59,
		"WorldcutterStages": 1, "WorldcutterStageLimit": 3, "WorldcutterMorePerAdditionalStage": 150,
	})
	m.Groups[0].Gems[0].Level = 20
	m.Groups[0].Gems[0].Quality = 20
	m.Config["worldcutterStages"] = build.ConfigValue{Value: "4"}
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 290, "AverageDamage": 232, "WorldcutterStages": 3,
		"ActionStunThresholdPct": 100, "BaseManaCost": 140,
		"WorldcutterBloodBaseDamagePerSecond": 7580.0 / 60, "WorldcutterSandAttackPct": 37,
	})
	if _, ok := r.Stats["FullDPS"]; ok {
		t.Fatal("Период полного цикла пока не подтверждён")
	}
}

func TestWorldcutterNeedsTwoHandedSword(t *testing.T) {
	w, m := worldcutterBuild(t)
	w.Items = append(w.Items, baseItem{Name: "Test Sword", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{
		ID: "Metadata/Items/Weapons/OneHandWeapons/OneHandSwords/FourOneHandSword1", Weapon: [4]int{15, 25, 800, 500},
	}})
	m.Items[0].Raw = "Test Sword"
	if _, ok := modelResult(t, w, m).Stats["AttackDamagePct"]; ok {
		t.Fatal("Одноручный меч не подходит")
	}
}
