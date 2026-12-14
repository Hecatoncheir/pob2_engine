package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"testing"
)

func TestSocketedEquipment(t *testing.T) {
	w := newSession(t)
	w.Items = []baseItem{
		{Name: "Plate", Slots: []string{"Body Armour"}, Defence: [3]float64{100}, Item: clientmeta.Item{ID: "Metadata/Items/Armours/BodyArmours/Test"}},
		{Name: "Wand", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{ID: "Metadata/Items/Weapons/OneHandWeapons/Wands/Test"}},
		{Name: "Bow", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{ID: "Metadata/Items/Weapons/TwoHandWeapons/Bows/Test", Weapon: [4]int{10, 20, 1000, 500}}},
	}
	t.Log("Варианты для оружия, чар и защиты", len(runeOptions[1]), len(runeOptions[3]), len(runeOptions[4]))
	plate := w.parseItem("Plate\nRune sockets: 2\nRune: RuneFire\nRune: RuneEnhanceLesser")
	if plate.runes.invalid != "" || plate.defenceValues()["Armour"] != 114.0 || plate.mods.Resolve("FireResist", nil).Base != 14 || plate.level != 15 {
		t.Fatal(plate)
	}
	wand := w.parseItem("Wand\nRune sockets: 1\nRune: RuneFire")
	if wand.mods.Resolve("GainFire", nil).Base != 14 {
		t.Fatal(wand)
	}
	bow := w.parseItem("Bow\nRune sockets: 2\nRune: RuneEnhancePerfect\nRune: RunePhysical")
	if bow.weapon == nil || bow.weapon.Min != 19 || bow.weapon.Max != 34 {
		t.Fatal(bow.weapon)
	}
	for _, raw := range []string{"Plate\nRune: RuneFire", "Wand\nRune sockets: 2", "Plate\nRune sockets: 1\nRune: bad", "Plate\nRune sockets: 1\nRune: RuneFire\nRune: RuneFire", "Plate\nArmour: 100\nRune sockets: 1\nRune: RuneEnhance"} {
		v := w.parseItem(raw)
		if v.runes.invalid == "" || v.mods.Resolve("FireResist", nil).Base != 0 {
			t.Fatal(raw)
		}
	}
	imp := characterItem{BaseType: "Plate", RuneMods: []string{"+30 to maximum Life"}}
	v := w.parseItem(imp.rawText())
	if v.runes.limit != 0 || v.mods.Resolve("LifeBonus", nil).Base != 30 {
		t.Fatal(v)
	}
}
