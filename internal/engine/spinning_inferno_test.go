package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func TestSpinningInfernoMaces(t *testing.T) {
	w, m := maceBuild(t)
	skill := rotationGem("SkillGemSpinningInferno", 10)
	w.Gems = []gem{{ID: skill.ID}}
	m.Groups[0].Gems = []build.Gem{skill}
	m.Level = 90
	m.Config = map[string]build.ConfigValue{
		"critChance": {Value: "0"}, "hitChance": {Value: "100"}, "igniteChance": {Value: "0"},
		"useEnemyArmour": {Value: "false"}, "rotationSeconds": {Value: "3"},
	}
	// Снимок 27615557: 191/312% урона, 70% конверсии и 2100 мс
	// добавочного времени. Для булавы с уроном 6–10 получается 15/25 за удар.
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 191, "AttackSeconds": 2.79, "ConversionPct": 70, "Group1Strikes": 1, "FullDPS": 5,
	})
	w.Items[0] = baseItem{Name: "Felled Greatclub", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{
		ID: "Metadata/Items/Weapons/TwoHandWeapons/TwoHandMaces/FourTwoHandMace1", Weapon: [4]int{6, 10, 690, 500},
	}}
	m.Items[0].Raw = "Felled Greatclub"
	m.Groups[0].Gems[0].Level = 20
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 312, "AttackSeconds": 2.79, "ConversionPct": 70, "Group1Strikes": 1, "FullDPS": 25 / 3.0,
	})
}

func TestSpinningInfernoRequiresMace(t *testing.T) {
	w, m := spearfieldBuild(t)
	skill := rotationGem("SkillGemSpinningInferno", 10)
	w.Gems = []gem{{ID: skill.ID}}
	m.Groups[0].Gems = []build.Gem{skill}
	r := modelResult(t, w, m)
	if r.Stats["FullDPS"] != 0 || r.Stats["Group1Strikes"] != 0 {
		t.Fatal("Копьё не подходит")
	}
}
