package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestMeditationOverflowsUntilDamaged(t *testing.T) {
	w, m := rotationModel(t)
	const id = "Metadata/Items/Gem/SkillGemAscendancyMeditate"
	w.Gems = append(w.Gems, gem{ID: id})
	m.Groups[0].Gems = []build.Gem{{ID: id, Level: 10, Enabled: true}}
	w.Items[0].Defence = [3]float64{0, 0, 500}
	m.Items = []build.Item{{ID: 1, Raw: "Brimmed Helm"}}
	m.Slots = map[string]int{"Helmet": 1}
	m.Config = map[string]build.ConfigValue{"rotationSeconds": {Value: "4"}}
	r := modelResult(t, w, m)
	s := r.Stats
	if s["EnergyShield"] <= 0 || s["EnergyShieldRechargePerSecond"] <= 0 {
		t.Fatal("Нет базы щита")
	}
	checkValues(t, r, map[string]float64{"MeditationRechargePerSecond": s["EnergyShieldRechargePerSecond"] * 1.6, "MeditationShieldLimit": s["EnergyShield"] * 1.5, "MeditationShieldRecovered": s["EnergyShield"] * .5})
	m.Config["incomingInterval"] = build.ConfigValue{Value: "0.5"}
	m.Config["physicalHit"] = build.ConfigValue{Value: "70"}
	m.Groups[0].Gems[0].Level = 20
	m.Groups[0].Gems[0].Quality = 20
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"MeditationRechargePerSecond": s["EnergyShieldRechargePerSecond"] * 2.1, "MeditationSeconds": .5, "MeditationInterrupted": 1, "MeditationShieldRecovered": s["EnergyShieldRechargePerSecond"] * 2.1 * .5})
}
