package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"testing"
)

func TestRunicWardBase(t *testing.T) {
	items, err := clientmeta.Items(clientHash, 1969)
	if err != nil {
		t.Fatal(err)
	}
	const id = "Metadata/Items/Armours/Boots/FourBootsDex4VerisiumUnique1"
	var boots clientmeta.Item
	count := 0
	for _, item := range items {
		if item.RunicWard > 0 {
			count++
		}
		if item.ID == id {
			boots = item
		}
	}
	if count != 726 || boots.RunicWard != 33 {
		t.Fatal(count, boots)
	}
	w := newSession(t)
	w.Items = []baseItem{{Name: "Runemastered Studded Boots", Slots: []string{"Boots"}, Item: boots, Defence: [3]float64{0, 133, 0}}}
	if w.Items[0].entry()["runicWard"] != 33.0 {
		t.Fatal("Нет барьера в каталоге")
	}
	for header, want := range map[string]float64{"": 33, "\nWard: 39": 39, "\nРунический барьер: 41": 41} {
		item := w.parseItem("Runemastered Studded Boots" + header)
		if item.defenceValues()["RunicWard"] != want {
			t.Fatal(header, item.defenceValues())
		}
		result := calculation.Result{Stats: map[string]float64{}, Modifiers: item.mods}
		bladeProperties(&result)
		checkValues(t, result, map[string]float64{"MaxRunicWard": want, "RunicWardRegen": want * .05})
	}
}
