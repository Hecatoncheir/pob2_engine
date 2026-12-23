package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func superchargedSlamBuild(t *testing.T) (*Workbench, build.Model) {
	t.Helper()
	w, m := maceBuild(t)
	w.Items = append(w.Items, baseItem{Name: "Felled Greatclub", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{
		ID: "Metadata/Items/Weapons/TwoHandWeapons/TwoHandMaces/FourTwoHandMace1", Weapon: [4]int{10, 20, 625, 500},
	}})
	m.Items[0].Raw = "Felled Greatclub"
	g := rotationGem("SkillGemSuperchargedSlam", 10)
	w.Gems = []gem{{ID: g.ID}}
	m.Groups[0].Gems = []build.Gem{g}
	m.Level = 90
	m.Config["hitChance"] = build.ConfigValue{Value: "100"}
	m.Config["critChance"] = build.ConfigValue{Value: "0"}
	m.Config["useEnemyArmour"] = build.ConfigValue{Value: "false"}
	return w, m
}

func TestSuperchargedSlamBaseImpact(t *testing.T) {
	w, m := superchargedSlamBuild(t)
	m.Config["customMods"] = build.ConfigValue{Value: "100% increased Attack Speed"}
	// 10–20 × 138% даёт 14–28 после округления границ.
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 138, "AverageDamage": 21, "AttackSeconds": .85,
		"SuperchargedSlamStageLimit": 3, "SuperchargedSlamMorePerStage": 40,
		"ChannelMinSeconds": 1, "ChannelEndSeconds": 1, "ChannelBaseManaPerMinute": 1367,
	})
	m.Groups[0].Gems[0].Level = 20
	m.Groups[0].Gems[0].Quality = 20
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 254, "AverageDamage": 38, "AttackSeconds": .85, "SuperchargedSlamStageLimit": 4,
	})
	checkValues(t, r, map[string]float64{"ChannelHeldSeconds": 1, "Speed": .5, "ChannelManaPerSecond": r.Stats["ChannelBaseManaPerMinute"] / 60})
}

func TestSuperchargedSlamRequiresTwoHandMace(t *testing.T) {
	w, m := superchargedSlamBuild(t)
	m.Items[0].Raw = "Wooden Club"
	r := modelResult(t, w, m)
	if _, ok := r.Stats["AttackDamagePct"]; ok {
		t.Fatal("Одноручная булава не подходит")
	}
}

func TestSuperchargedSlamHitStages(t *testing.T) {
	w, m := superchargedSlamBuild(t)
	m.Groups[0].Gems[0].Level = 20
	m.Config["superchargedSlamStages"] = build.ConfigValue{Value: "4"}
	// +120% к попаданию при трёх стадиях и +160% при четырёх.
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"SuperchargedSlamStages": 3, "AverageDamage": 84})
	m.Groups[0].Gems[0].Quality = 20
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"SuperchargedSlamStages": 4, "AverageDamage": 99})
}
