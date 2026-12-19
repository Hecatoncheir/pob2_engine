package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func bonespearBuild(t *testing.T) (*Workbench, build.Model) {
	t.Helper()
	w, m := spearfieldBuild(t)
	skill := rotationGem("SkillGemBonespearField", 10)
	w.Gems = []gem{{ID: skill.ID}}
	m.Groups[0].Gems = []build.Gem{skill}
	w.Items = append(w.Items, baseItem{Name: "Bronze Greaves", Slots: []string{"Boots"}, Item: clientmeta.Item{
		ID: "Metadata/Items/Armours/Boots/FourBootsStr3",
	}})
	m.Items = append(m.Items, build.Item{ID: 3, Raw: "Rarity: UNIQUE\nThe Infinite Pursuit\nBronze Greaves"})
	m.Slots["Boots"] = 3
	m.Config["hazardsCrossed"] = build.ConfigValue{Value: "1"}
	m.Config["hazardDelay"] = build.ConfigValue{Value: "0.5"}
	return w, m
}

func TestBonespearFieldExplosion(t *testing.T) {
	w, m := bonespearBuild(t)
	// База 5–9: при 51% округляется в 3–5, при 102% — в 5–9.
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"AttackDamagePct": 51, "Group1Strikes": 1, "FullDPS": 4 / 1.5, "ImpalesApplied": 1})
	if magnitude := r.Modifiers.Resolve("ImpaleMagnitude", nil).Apply(1, modifier.Exact); magnitude != 4 {
		t.Fatal("Прокол должен получать 300% итогового усиления", magnitude)
	}
	m.Groups[0].Gems[0].Level = 20
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"AttackDamagePct": 102, "Group1Strikes": 1, "FullDPS": 7 / 1.5, "ImpalesApplied": 1})
}

func TestBonespearFieldRejectsWand(t *testing.T) {
	w, m := bonespearBuild(t)
	w.Items = append(w.Items, baseItem{Name: "Withered Wand", Slots: []string{"Weapon 1", "Weapon 2"}, Item: clientmeta.Item{
		ID: "Metadata/Items/Weapons/OneHandWeapons/Wands/FourWand1",
	}})
	m.Items[0].Raw = "Withered Wand"
	r := modelResult(t, w, m)
	if _, ok := r.Stats["AttackDamagePct"]; ok {
		t.Fatal("Жезл не должен подменять урон без оружия")
	}
	delete(m.Slots, "Weapon 1")
	m.Slots["Weapon 2"] = 1
	r = modelResult(t, w, m)
	if _, ok := r.Stats["AttackDamagePct"]; ok {
		t.Fatal("Жезл во второй руке не должен разрешать атаку без оружия")
	}
}

func TestBonespearFieldUnarmedAndGrant(t *testing.T) {
	w, m := bonespearBuild(t)
	delete(m.Slots, "Weapon 1")
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"WeaponPhysicalMin": 2, "WeaponPhysicalMax": 8, "Group1Strikes": 1, "ImpalesApplied": 1})
	delete(m.Slots, "Boots")
	r = modelResult(t, w, m)
	if r.Stats["FullDPS"] != 0 || r.Stats["Group1Strikes"] != 0 {
		t.Fatal("Умение без предмета-источника не должно действовать")
	}
}
