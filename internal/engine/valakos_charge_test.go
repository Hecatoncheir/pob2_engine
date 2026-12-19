package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func TestValakoChargeRequiresLightningThreshold(t *testing.T) {
	w, m := maceBuild(t)
	w.Items = append(w.Items, baseItem{Name: "Ancestral Mail", Slots: []string{"Body Armour"}, Item: clientmeta.Item{
		ID: "Metadata/Items/Armours/BodyArmours/FourBodyStrDex8",
	}})
	const id = "Metadata/Items/Gems/SkillGemValakosCharge"
	w.Gems = []gem{{ID: id}}
	m.Groups[0].Gems = []build.Gem{{ID: id, Level: 10, Enabled: true}}
	m.Level = 90
	m.Items = append(m.Items, build.Item{ID: 3, Raw: "Rarity: UNIQUE\nLightning Coil\nAncestral Mail"})
	m.Slots["Body Armour"] = 3
	m.Config["critChance"] = build.ConfigValue{Value: "0"}
	m.Config["valakoLightningHitDamage"] = build.ConfigValue{Value: "166"}
	m.Config["enemyDistance"] = build.ConfigValue{Value: "3"}

	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"base.lightning.min": 25, "base.lightning.max": 484, "AverageDamage": 254.5,
		"ValakoTriggers": 1, "ValakoLightningThreshold": 166, "ValakoChains": 4,
		"ElectrocuteMultiplier": 0.5,
	})
	if r.Stats["FullDPS"] > 0 || !r.Modifiers.Resolve("CannotShock", nil).Known {
		t.Fatal("Показан повторяемый DPS или разрешён шок от молнии Валако")
	}
	m.Groups[0].Gems[0].Level, m.Groups[0].Gems[0].Quality = 20, 20
	m.Config["valakoLightningHitDamage"] = build.ConfigValue{Value: "628"}
	checkValues(t, modelResult(t, w, m), map[string]float64{
		"base.lightning.min": 102, "base.lightning.max": 1942, "AverageDamage": 1022,
		"ValakoTriggers": 1, "ValakoLightningThreshold": 628, "ValakoChains": 7,
	})
	m.Config["valakoLightningHitDamage"] = build.ConfigValue{Value: "627"}
	if modelResult(t, w, m).Stats["ValakoTriggers"] > 0 {
		t.Fatal("Молния сработала до достижения порога")
	}
	m.Config["valakoLightningHitDamage"] = build.ConfigValue{Value: "628"}
	m.Config["enemyDistance"] = build.ConfigValue{Value: "3.01"}
	if modelResult(t, w, m).Stats["ValakoTriggers"] > 0 {
		t.Fatal("Молния нашла первую цель за пределами области")
	}
	m.Config["enemyDistance"] = build.ConfigValue{Value: "3"}
	m.Items[2].Raw = "Ancestral Mail"
	if modelResult(t, w, m).Stats["ValakoTriggers"] > 0 {
		t.Fatal("Обычный доспех даровал умение")
	}
}
