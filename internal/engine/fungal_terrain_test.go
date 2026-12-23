package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestFungalTerrainExplosionAndCloudAreDistinct(t *testing.T) {
	w, m := maceBuild(t)
	const id = "Metadata/Items/Gems/SkillGemFungalTerrain"
	w.Gems = []gem{{ID: id}}
	m.Groups[0].Gems = []build.Gem{{ID: id, Level: 10, Enabled: true}}
	delete(m.Config, "castSeconds")
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "10"}
	m.Config["critChance"] = build.ConfigValue{Value: "0"}

	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"FungalMushroomLimit": 18, "FungalMushroomsPerUse": 6, "CastSeconds": 1})
	if r.Stats["AverageDamage"] > 0 {
		t.Fatal("Посадка грибов ошибочно рассчитана как попадание")
	}
	if _, err := chooseVariant(m, 2); err != nil {
		t.Fatal("Взрыв недоступен при выборе части умения:", err)
	}

	m.Groups[0].Gems[0].StatSet = 2
	m.Config["fungalMushroomContact"] = build.ConfigValue{Value: "true"}
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"base.physical.min": 47, "base.physical.max": 71, "AverageDamage": 59,
		"FungalSporeBaseDPS": 3947.0 / 60, "FungalSporeSeconds": 4,
		"SecondaryRadius": 10, "TertiaryRadius": 15,
	})
	if r.Stats["FullDPS"] <= 0 || r.Stats["FullDotDPS"] > 0 || r.Stats["FungalSporeContactDPS"] > 0 {
		t.Fatal("Облако без условия контакта включено в DPS")
	}

	m.Groups[0].Gems[0].Level, m.Groups[0].Gems[0].Quality = 20, 20
	m.Config["fungalSporeContact"] = build.ConfigValue{Value: "true"}
	checkValues(t, modelResult(t, w, m), map[string]float64{
		"base.physical.min": 225, "base.physical.max": 338, "AverageDamage": 281.5,
		"FungalSporeBaseDPS": 18783.0 / 60, "FungalSporeContactDPS": 18783.0 / 60, "QualityCastSpeed": 20,
	})
	m.Config["fungalMushroomEarlyOther"] = build.ConfigValue{Value: "true"}
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"FungalMushroomEarlyLessPct": 80, "AverageDamage": 56.5})
	checkValues(t, r, map[string]float64{"FungalSporeContactDPS": 18783.0 / 60 * .2})
	m.Config["fungalMushroomContact"] = build.ConfigValue{Value: "false"}
	if modelResult(t, w, m).Stats["AverageDamage"] > 0 {
		t.Fatal("Получен урон без взрыва")
	}
}
