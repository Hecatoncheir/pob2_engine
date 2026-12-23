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
		"AttackDamagePct": 182, "AverageDamage": 36.5, "AttackSeconds": 2.666, "BaseManaCost": 59,
		"WorldcutterStages": 1, "WorldcutterStageLimit": 3, "WorldcutterMorePerAdditionalStage": 150,
	})
	m.Groups[0].Gems[0].Level = 20
	m.Groups[0].Gems[0].Quality = 20
	m.Config["worldcutterStages"] = build.ConfigValue{Value: "4"}
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 333, "AverageDamage": 266.5, "WorldcutterStages": 3,
		"ActionStunThresholdPct": 100, "BaseManaCost": 140,
		"WorldcutterBloodBaseDamagePerSecond": 10612.0 / 60, "WorldcutterSandAttackPct": 37,
	})
	if r.Stats["FullDPS"] <= 0 || r.Stats["Group1Uses"] == 0 {
		t.Fatal("Пропущен выпуск удара")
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

func TestWorldcutterStances(t *testing.T) {
	w, m := worldcutterBuild(t)
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "4"}
	m.Config["supportChannelSeconds"] = build.ConfigValue{Value: "1"}
	base := modelResult(t, w, m).Stats
	checkValues(t, modelResult(t, w, m), map[string]float64{"Group1Uses": 2, "ChannelHeldSeconds": 1, "ChannelEndSeconds": 2.666 * .37, "BaseManaCost": 59})
	m.Config["onBloodStance"] = build.ConfigValue{Value: "true"}
	s := modelResult(t, w, m).Stats
	if s["FullDotDPS"] <= 0 || s["WorldcutterBloodSeconds"] > 4 || s["FullDPS"] <= base["FullDPS"] {
		t.Fatalf("Кровавая земля %v, %v", s["WorldcutterBloodSeconds"], s["FullDotDPS"])
	}
	delete(m.Config, "onBloodStance")
	m.Config["onSandStance"] = build.ConfigValue{Value: "true"}
	r := modelResult(t, w, m)
	if r.Stats["FullDotDPS"] > 0 || r.Stats["FullHitDPS"] <= base["FullHitDPS"] {
		t.Fatalf("Стена ветра %v, %v", r.Stats["FullHitDPS"], base["FullHitDPS"])
	}
}
