package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestCurseOnBlockThreshold(t *testing.T) {
	w, m := rotationModel(t)
	meta := build.Gem{ID: "Metadata/Items/Gems/SkillGemCastCurseOnBlock", Enabled: true, Level: 10}
	hex := build.Gem{ID: "Metadata/Items/Gems/SkillGemFlammability", Enabled: true, Level: 10}
	w.Gems = append(w.Gems, gem{ID: meta.ID}, gem{ID: hex.ID})
	m.Groups = []build.Group{{Enabled: true, Gems: []build.Gem{meta, hex}}, {Enabled: true, Gems: []build.Gem{rotationGem("SkillGemFireball", 10)}}}
	m.MainGroup = 2
	m.Config = map[string]build.ConfigValue{"campaignSpirit": {Value: "100"}, "blockRate": {Value: "2"}, "rotationSeconds": {Value: "1.49"}}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"TriggerEnergyCapacity": 70, "TriggerEnergyGained": 63.5, "TriggerActivations": 0})
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "1.5"}
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"TriggerEnergyGained": 95.25, "TriggerActivations": 1, "TriggerEnergyRemaining": 0, "TriggeredCasts": 1})
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "4"}
	on := modelResult(t, w, m)
	checkValues(t, on, map[string]float64{"FlammabilityPlayerFirstActive": 3, "FlammabilityPlayerActiveSeconds": 1})
	m.Config["blockRate"] = build.ConfigValue{Value: "0"}
	off := modelResult(t, w, m)
	if off.Stats["TriggerActivations"] != 0 || off.Stats["FullDPS"] >= on.Stats["FullDPS"] || off.Stats["RotationManaSpent"] >= on.Stats["RotationManaSpent"] {
		t.Fatal("Проклятие должно менять расход и последующие попадания", off.Stats["FullDPS"], on.Stats["FullDPS"], on.Issues)
	}
	m.Groups[0].Gems[1] = rotationGem("SkillGemFireball", 10)
	bad := modelResult(t, w, m)
	if bad.Stats["TriggerEnergyCapacity"] != 0 {
		t.Fatal("Вложенный огненный шар не является проклятием")
	}
}
