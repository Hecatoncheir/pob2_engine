package engine

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func newSession(t *testing.T) *Workbench {
	t.Helper()
	t.Setenv("POB2_GAME_DATA", "")
	c, err := load()
	if err != nil {
		t.Fatal(err)
	}
	w := &Workbench{Calculator: c}
	call(t, w, "createBuild", row{"classId": 6, "level": 22})
	return w
}

func call(t *testing.T, w *Workbench, method string, args row) row {
	t.Helper()
	v, err := w.Call(t.Context(), method, args)
	if err != nil {
		t.Fatal(method, err)
	}
	var out row
	if err = json.Unmarshal(v.Result, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func checkStat(t *testing.T, w *Workbench, stat string, want float64) {
	t.Helper()
	r, err := w.Calculate(t.Context(), w.doc)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := r.Stats[stat]
	if r.Mode != source || r.Status != "partial" || !ok || math.Abs(got-want) > 1e-8 {
		t.Fatalf("%s = %v, ожидалось %v, режим %s", stat, got, want, r.Mode)
	}
}

func TestWorkshopOffline(t *testing.T) {
	w := newSession(t)
	checkStat(t, w, "Str", 15)
	item := row{"slot": "Ring 1", "raw": "Редкость: Редкий\nПроба\nКольцо\n--------\n+21 к силе\n+12% к сопротивлению огню\nНеизвестный эффект"}
	original := w.doc
	preview := call(t, w, "compareItem", item)
	if preview["comparison"] == nil || w.revision != 1 || w.doc != original {
		t.Fatal("ошибка примерки")
	}
	checkStat(t, w, "Str", 15)
	item["expectedRevision"] = 1
	call(t, w, "equipItem", item)
	if _, err := w.Call(t.Context(), "equipItem", item); err == nil || w.revision != 2 {
		t.Fatal("допущена повторная запись")
	}
	checkStat(t, w, "Str", 36)
	checkStat(t, w, "FireResist", 12)
	call(t, w, "treeAction", row{"id": 3936, "action": "allocate"})
	checkStat(t, w, "tree.melee", 10)
	data := call(t, w, "exportBuild", nil)
	call(t, w, "loadBuild", data)
	checkStat(t, w, "Str", 36)
	checkStat(t, w, "tree.melee", 10)
	call(t, w, "treeAction", row{"id": 3936, "action": "refund"})
	checkStat(t, w, "PassivePoints", 0)
}

func TestSlotAndWeaponSets(t *testing.T) {
	w := newSession(t)
	w.Items = []baseItem{{Name: "Band", Slots: []string{"Ring 1", "Ring 2"}}}
	if _, err := w.Call(t.Context(), "equipItem", row{"slot": "Helmet", "raw": "Band\n+12 to Strength"}); err == nil || w.revision != 1 {
		t.Fatal("неверный слот")
	}
	call(t, w, "equipItem", row{"slot": "Weapon 1", "raw": "First\n+4 to Strength"})
	call(t, w, "equipItem", row{"slot": "Weapon 1 Swap", "raw": "Second\n+7 to Strength"})
	checkStat(t, w, "Str", 19)
	checkSlotVisibility(t, w, false)
	call(t, w, "selectWeaponSet", row{"index": 2})
	checkStat(t, w, "Str", 22)
	checkSlotVisibility(t, w, true)
}

func checkSlotVisibility(t *testing.T, w *Workbench, second bool) {
	t.Helper()
	report := call(t, w, "getBuildReport", nil)
	visible := map[string]any{}
	for _, v := range report["slots"].([]any) {
		slot := v.(map[string]any)
		visible[slot["name"].(string)] = slot["visible"]
	}
	for slot, want := range map[string]bool{"Weapon 1": !second, "Weapon 2": !second, "Weapon 1 Swap": second, "Weapon 2 Swap": second, "Helmet": true} {
		if visible[slot] != want {
			t.Errorf("ячейка %s: видимость %v вместо %v", slot, visible[slot], want)
		}
	}
}

func TestGemTooltipTitle(t *testing.T) {
	w := newSession(t)
	w.Gems = []gem{{ID: "spell", Name: "Frost", RU: "Мороз", Description: "Freezes", DescriptionRu: "Замораживает", Damage: map[int][]any{1: {"cold", 10.0, 12.0}}}}
	tip := call(t, w, "getGemTooltip", row{"id": "spell", "level": 1})
	lines := tip["lines"].([]any)
	if tip["ru"] != "Мороз" || len(lines) != 4 || lines[0].(map[string]any)["text"] != "Frost" || lines[2].(map[string]any)["ru"] != "Замораживает" || lines[3].(map[string]any)["text"] != "Урон холодом 10–12" {
		t.Fatalf("неверное описание камня: %v", tip)
	}
}

func TestSpellPreview(t *testing.T) {
	w := newSession(t)
	w.Gems = []gem{{ID: "spell", Damage: map[int][]any{1: {"cold", 10.0, 30.0}}}}
	w.rules["speed"] = clientmeta.Support{Effects: map[string]float64{"cast": 15}, Costs: map[int]int{1: 100}}
	m := build.Model{Class: w.classes[0].Name, MainGroup: 1, Groups: []build.Group{{Enabled: true, Gems: []build.Gem{{ID: "spell", Enabled: true, Level: 1}}}}, Config: map[string]build.ConfigValue{"castSeconds": {Value: "1"}}}
	before, err := w.hitDPS(t.Context(), m, compareArmourRotation(m))
	if err != nil || before == nil || *before != 20 {
		t.Fatal("базовый урон", before, err)
	}
	result, err := w.variant(t.Context(), m, before, "speed", compareArmourRotation(m))
	if err != nil || result.Delta == nil || math.Abs(*result.Delta-3) > 1e-8 {
		t.Fatal("поддержка скорости", result, err)
	}
	missing, err := w.variant(t.Context(), m, before, "unknown", compareArmourRotation(m))
	if err != nil || missing.Error == nil || missing.After != nil || len(m.Groups[0].Gems) != 1 {
		t.Fatal("вариант изменил исходную группу или выдал фиктивный урон")
	}
}

func TestBadClientData(t *testing.T) {
	file := filepath.Join(t.TempDir(), "client-data.json")
	t.Setenv("POB2_GAME_DATA", file)
	if _, err := readClient(); err == nil {
		t.Fatal("явно указанный файл отсутствует")
	}
	if err := os.WriteFile(file, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readClient(); err == nil {
		t.Fatal("не проверена контрольная сумма")
	}
}
