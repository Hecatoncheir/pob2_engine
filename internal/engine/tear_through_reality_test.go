package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func TestTearThroughRealityDashAndReadyStancePart(t *testing.T) {
	w, m := maceBuild(t)
	w.Items = append(w.Items, baseItem{Name: "Commander Sword", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{
		ID: "Metadata/Items/Weapons/OneHandWeapons/OneHandSwords/FourOneHandSword12", Weapon: [4]int{100, 100, 1000, 500},
	}})
	const sword = "Rarity: UNIQUE\nBenevolence\nCommander Sword"
	m.Items[0].Raw = sword
	skill := rotationGem("SkillGemTearThroughReality", 10)
	w.Gems = []gem{{ID: skill.ID}}
	m.Groups[0].Gems = []build.Gem{skill}
	m.Config["hitChance"] = build.ConfigValue{Value: "100"}
	m.Config["critChance"] = build.ConfigValue{Value: "0"}

	checkValues(t, modelResult(t, w, m), map[string]float64{
		"AttackDamagePct": 287, "ChaosAverage": 287, "FireAverage": 287, "ManaCost": 23, "Cooldown": 4,
		"TearIgniteSourceDamagePct": 421, "TearDurationSeconds": 7,
	})
	m.Groups[0].Gems[0].Level = 20
	m.Groups[0].Gems[0].Quality = 20
	checkValues(t, modelResult(t, w, m), map[string]float64{
		"AttackDamagePct": 572, "ChaosAverage": 572, "FireAverage": 572, "ManaCost": 37,
		"TearIgniteSourceDamagePct": 974,
	})
	m.Groups[0].Gems[0].StatSet = 2
	r := modelResult(t, w, m)
	if r.Stats["AttackDamagePct"] > 0 || r.Stats["FullDPS"] > 0 {
		t.Fatal("Пламя разрыва ошибочно рассчитано как прямое попадание")
	}
	m.Groups[0].Gems[0].StatSet = 1
	m.Items[0].Raw = "Commander Sword"
	if modelResult(t, w, m).Stats["AttackDamagePct"] > 0 {
		t.Fatal("Обычный меч даровал Прорыв сквозь реальность")
	}
}
