package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func TestGalvanicFieldSeparatesBuffFromOrbHit(t *testing.T) {
	w, m := maceBuild(t)
	w.Items = append(w.Items, baseItem{Name: "Galvanic Wand", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{
		ID: "Metadata/Items/Weapons/OneHandWeapons/Wands/FourWand6",
	}})
	const id = "Metadata/Items/Gems/SkillGemGalvanicField"
	w.Gems = []gem{{ID: id}}
	m.Groups[0].Gems = []build.Gem{{ID: id, Level: 10, Enabled: true}}
	m.Items[0].Raw = "Galvanic Wand"
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "10"}
	m.Config["critChance"] = build.ConfigValue{Value: "0"}
	if _, err := chooseVariant(m, 2); err != nil {
		t.Fatal("Сфера недоступна при выборе части умения:", err)
	}

	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"GalvanicBuffShockMorePct": 30, "GalvanicOrbLimit": 1})
	if r.Stats["Group1Strikes"] > 0 || r.Stats["FullDPS"] > 0 {
		t.Fatal("Положительный эффект ошибочно нанёс урон")
	}

	m.Groups[0].Gems[0].StatSet = 2
	m.Config["galvanicFieldAttached"] = build.ConfigValue{Value: "true"}
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"base.lightning.min": 2, "base.lightning.max": 31, "AverageDamage": 16.5,
		"GalvanicBoltSeconds": .6, "SkillEffectSeconds": 8, "SkillRadius": 19, "SecondaryRadius": 35, "GalvanicOrbChains": 3,
	})
	checkValues(t, r, map[string]float64{"GalvanicBolts": 13, "Group1Uses": 0, "Group1Strikes": 13})
	if r.Stats["FullDPS"] <= 0 || !r.Modifiers.Resolve("CannotShock", nil).Known {
		t.Fatal("Сфера должна наносить урон без самостоятельного наложения шока")
	}
	m.Groups[0].Gems[0].Level, m.Groups[0].Gems[0].Quality = 20, 20
	checkValues(t, modelResult(t, w, m), map[string]float64{
		"base.lightning.min": 7, "base.lightning.max": 139, "AverageDamage": 73, "GalvanicOrbChains": 5,
	})
	m.Config["galvanicFieldAttached"] = build.ConfigValue{Value: "false"}
	if modelResult(t, w, m).Stats["AverageDamage"] > 0 {
		t.Fatal("Сфера ударила без прикрепления к цели")
	}
	m.Config["galvanicFieldAttached"] = build.ConfigValue{Value: "true"}
	m.Items[0].Raw = "Wooden Club"
	if modelResult(t, w, m).Stats["AverageDamage"] > 0 {
		t.Fatal("Булава даровала «Электризующее поле»")
	}
}
