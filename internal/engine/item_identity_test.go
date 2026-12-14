package engine

import (
	"encoding/json"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func TestRareBaseAndRequirements(t *testing.T) {
	w := newSession(t)
	w.Items = []baseItem{
		{Name: "Moon", RU: "Луна", Slots: []string{"Helmet"}, Item: clientmeta.Item{ID: "MoonHelm"}},
		{Name: "Moon", RU: "Луна", Slots: []string{"Ring 1", "Ring 2"}, Item: clientmeta.Item{ID: "MoonRing", Requires: [3]int{3, 5, 7}}},
	}
	raw := "Класс предмета: Кольца\nРедкость: Редкое\nЛуна\nЛуна\nНеизвестный эффект\nСила: 2\nЛовкость: 12\nInt: 900\n+999 to Intelligence"
	e := w.parseItem(raw)
	if e.baseID != "MoonRing" || e.baseLine != 4 || len(e.unknown) != 1 || e.requires() != [3]int{3, 12, 900} {
		t.Fatal(e)
	}
	for _, slot := range []string{"Ring 1", "Ring 2", "Helmet"} {
		if _, err := w.Call(t.Context(), "equipItem", row{"slot": slot, "raw": raw}); err == nil {
			t.Fatal(slot)
		}
	}
	if w.parseItem("Rarity: Rare\nName\nMoon\nBase ID: MoonHelm").baseID != "MoonHelm" {
		t.Fatal("Код базы")
	}
}
func TestImportedRequirements(t *testing.T) {
	w := newSession(t)
	var item characterItem
	data := `{"baseType": "Unknown Wand", "itemClass": "Wands", "id": "instance", "requirements": [{"name": "Level", "values": [["12", 0]]}, {"name": "Str", "values": [["15", 0]]}, {"name": "Dexterity", "values": [["20", 0]]}, {"name": "Интеллект", "values": [["25", 0]]}]}`
	if err := json.Unmarshal([]byte(data), &item); err != nil {
		t.Fatal(err)
	}
	e := w.parseItem(item.rawText())
	if e.requires() != [3]int{15, 20, 25} || e.level != 12 || e.baseID != "" || !compatible(e, "Weapon 1 Swap") || compatible(e, "Helmet") {
		t.Fatal(e)
	}
}
func TestInvalidOffHandSkipped(t *testing.T) {
	w, m, _ := boltBuild(t)
	m.Items = append(m.Items, build.Item{ID: 3, Raw: "Item Class: Shields\nUnknown Shield\n+100 to Strength"})
	for _, set := range []int{1, 2} {
		m.WeaponSet = set
		slot := "Weapon 2"
		if set == 2 {
			slot += " Swap"
		}
		ref := modelResult(t, w, m)
		m.Slots[slot] = 3
		r := modelResult(t, w, m)
		checkValues(t, r, map[string]float64{"Str": ref.Stats["Str"], "FullDPS": ref.Stats["FullDPS"]})
		checkWarning(t, r, "item.3."+slot)
		if m.Slots[slot] != 3 {
			t.Fatal("Изменён исходный набор")
		}
	}
}
func TestUnknownBaseLine(t *testing.T) {
	w := newSession(t)
	for _, raw := range []string{"Item Class: Rings\nUnknown Ring", "Редкость: Уникальная\nЗвезда\nНезнакомая база", "Rarity: Rare\nНезнакомый предмет\n+1 to Strength"} {
		e := w.parseItem(raw)
		if e.baseLine == 0 || !e.unverified {
			t.Fatal(e)
		}
	}
}
