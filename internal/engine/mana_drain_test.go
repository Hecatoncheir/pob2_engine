package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestManaDrainLeechesWithoutHit(t *testing.T) {
	w, m := rotationModel(t)
	const id = "Metadata/Items/Gem/SkillGemManaDrain"
	w.Gems = append(w.Gems, gem{ID: id})
	m.Groups[0].Gems = []build.Gem{{ID: id, Level: 10, Enabled: true}}
	m.Config = map[string]build.ConfigValue{"initialMana": {Value: "0"}, "rotationSeconds": {Value: "1.5"}, "enemyLeechResistance": {Value: "0"}}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"ManaDrainAmount": 144, "ManaDrainSeconds": 1 / .3, "ManaDrainHinderPct": 30, "ManaDrainHinderSeconds": 4, "RotationManaLeechGenerated": 144, "RotationManaLeeched": (1.5 - .85) * .3 * 144})
	if r.Stats["FullDPS"] > 0 {
		t.Error("Похищение маны засчитано как попадание")
	}
	m.Groups[0].Gems[0].Level = 20
	m.Groups[0].Gems[0].Quality = 20
	m.Config["enemyLeechResistance"] = build.ConfigValue{Value: "50"}
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"ManaDrainAmount": (408 + 90) * .5, "RotationManaLeechGenerated": 249})
	m.Config["enemyLeechResistance"] = build.ConfigValue{Value: "100"}
	if modelResult(t, w, m).Stats["RotationManaLeechGenerated"] != 0 {
		t.Error("Похищение при полном сопротивлении")
	}
}
