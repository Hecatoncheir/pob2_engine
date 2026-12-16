package engine

import (
	"context"
	"encoding/json"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestCharacterPreviewNoMutation(t *testing.T) {
	w := newSession(t)
	before := w.doc
	raw := json.RawMessage(`{"character":{"class":"Warbringer","level":22,"passives":{"hashes":[3936,46325],"specialisations":{"set1":[46325],"set2":[38646],"set3":[]}},"equipment":[{"inventoryId":"Ring","baseType":"Iron Ring","explicitMods":["+21 to Strength"]}],"skills":[{"typeLine":"Unknown"}]}}`)
	preview, err := w.PreviewCharacter(t.Context(), raw)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Class != "Warrior" || preview.Ascendancy != "Warbringer" || preview.Passives != 3 || preview.Equipment != 1 || len(preview.Skipped) != 1 {
		t.Fatal(preview)
	}
	if _, err = w.GenerateCharacter(t.Context(), raw); err == nil {
		t.Fatal("неполный перенос должен требовать явного открытия копии")
	}
	if w.doc != before || w.revision != 1 {
		t.Fatal("просмотр изменил рабочую сборку")
	}
	call(t, w, "loadBuild", row{"xml": preview.XML})
	checkStat(t, w, "Str", 36)
	checkStat(t, w, "tree.melee", 20)
	call(t, w, "selectWeaponSet", row{"index": 2})
	checkStat(t, w, "tree.melee", 10)
}

func TestCharacterGemAndProperties(t *testing.T) {
	w := newSession(t)
	w.Gems = []gem{{ID: frostboltID, Name: "Frostbolt", RU: "Морозный шар", Levels: []int{1, 10}}, {ID: "Metadata/Items/Gems/SupportGemControlledDestruction", Name: "Controlled Destruction", Support: true, Levels: []int{1}}}
	in := characterItem{TypeLine: "Морозный шар", Properties: []itemField{{Name: "Level", Values: [][]json.RawMessage{{json.RawMessage(`"10"`)}}}, {Name: "Quality", Values: [][]json.RawMessage{{json.RawMessage(`"+15%"`)}}}}, SocketedItems: []characterItem{{TypeLine: "Controlled Destruction"}}}
	g, err := w.characterGroup(in)
	if err != nil || len(g.Gems) != 2 || g.Gems[0].ID != frostboltID || g.Gems[0].Quality != 15 || g.Gems[0].Level != 10 || g.Gems[1].Level != 1 {
		t.Fatal(g, err)
	}
}

func TestCharacterInvalid(t *testing.T) {
	w := newSession(t)
	for _, bad := range []string{
		`"passives":{"hashes":[3936],"specialisations":{"set3":[3936]}}`,
		`"passives":{"hashes":[3936],"specialisations":{"set1":[3936],"set2":[3936]}}`,
		`"passives":{"hashes":[3936],"specialisations":{"set1":[46325],"set2":[39581]}}`,
		`"equipment":[{"inventoryId":"Ring","baseType":"Iron Ring"},{"inventoryId":"Ring","baseType":"Iron Ring"}]`,
		`"equipment":[{"inventoryId":"Helm","baseType":"Iron Ring"}]`,
		`"equipment":[{"inventoryId":"Helm"}]`,
	} {
		_, err := w.PreviewCharacter(t.Context(), json.RawMessage(`{"level":22,"class":"Warrior",`+bad+`}`))
		if err == nil {
			t.Error(bad)
		}
	}
}

func TestPowerMatchesTooltipAndAllocation(t *testing.T) {
	w := newSession(t)
	before := w.doc
	var last uint32
	q := build.TreePowerQuery{Metric: "Evasion", MaxDistance: 10, Allocation: "unallocated"}
	power, err := w.ReadTreePower(t.Context(), w.doc, q, func(percent uint32) {
		if percent < last || percent > 100 {
			t.Fatal(percent)
		}
		last = percent
	})
	if err != nil || last != 100 || w.doc != before {
		t.Fatal(err, last)
	}
	if len(power.Entries) == 0 {
		q.Metric = "Armour"
		call(t, w, "equipItem", row{"slot": "Helmet", "raw": "Test helmet\nArmour: 100"})
		power, err = w.ReadTreePower(t.Context(), w.doc, q, nil)
		if err != nil {
			t.Fatal(err)
		}
	}
	i := slices.IndexFunc(power.Entries, func(v build.TreePowerEntry) bool { return v.Distance > 1 })
	if i < 0 {
		t.Fatal(power)
	}
	v := power.Entries[i]
	tip, err := w.ReadTreeNodeTooltip(t.Context(), w.doc, v.ID, true, false, build.AllocationWeaponSet1)
	if err != nil || v.Distance != tip.Points {
		t.Fatal(err, v, tip)
	}
	if !slices.ContainsFunc(tip.Lines, func(line build.TreeTooltipLine) bool { return strings.HasSuffix(line.Text, v.PowerText) }) {
		t.Fatal(v, tip.Lines)
	}
	r, err := w.Calculate(t.Context(), w.doc)
	if err != nil {
		t.Fatal(err)
	}
	call(t, w, "treeOptions", row{"mode": 1})
	call(t, w, "treeAction", row{"action": "allocate", "id": int(v.ID)})
	after, err := w.Calculate(t.Context(), w.doc)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(after.Stats[q.Metric]-r.Stats[q.Metric]-float64(v.Distance)*v.PathPower) > 1e-8 {
		t.Fatal(v)
	}
	call(t, w, "selectWeaponSet", row{"index": 2})
	checkStat(t, w, q.Metric, r.Stats[q.Metric])
	q.Allocation = "allocated"
	other, err := w.ReadTreePower(t.Context(), w.doc, q, nil)
	if err != nil || len(other.Entries) != 0 {
		t.Fatal(other, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = w.ReadTreePower(ctx, w.doc, q, nil); err == nil {
		t.Fatal("отмена расчёта не обработана")
	}
}

func TestComparisonUsesInspectedSet(t *testing.T) {
	w := newSession(t)
	call(t, w, "equipItem", row{"slot": "Weapon 1", "raw": "First\n+4 to Strength"})
	call(t, w, "equipItem", row{"slot": "Weapon 1 Swap", "raw": "Other\n+7 to Strength"})
	rev := w.revision
	preview := call(t, w, "compareItem", row{"slot": "Weapon 1 Swap", "raw": "Candidate\n+10 to Strength"})
	rows := preview["comparison"].(row)["rows"].([]any)
	i := slices.IndexFunc(rows, func(v any) bool { return v.(row)["id"] == "Str" })
	if i < 0 || rows[i].(row)["changeText"] != "+3" || rev != w.revision {
		t.Fatal(preview)
	}
	checkStat(t, w, "Str", 19)
}

func TestComparisonChartValues(t *testing.T) {
	rows := comparisonRows(map[string]float64{"FullDPS": 13.123456789}, map[string]float64{"FullDPS": 0})
	if rows[0]["beforeValue"] != 13.123456789 || rows[0]["afterValue"] != 0.0 {
		t.Fatal(rows)
	}
}

func TestComparisonMissingStat(t *testing.T) {
	values := comparisonRows(map[string]float64{"FullDPS": 42}, map[string]float64{"Armour": 0})
	if len(values) != 2 || values[0]["beforeText"] != nil || values[0]["afterText"] != "0" || values[1]["afterText"] != nil || values[1]["changeText"] != nil {
		t.Fatal(values)
	}
}

func TestPairBothSets(t *testing.T) {
	w := newSession(t)
	bow := baseItem{Name: "Crude Bow", Slots: []string{"Weapon 1"}}
	bow.ID = "Metadata/Items/Weapons/TwoHandWeapons/Bows/FourBow1"
	shield := baseItem{Name: "Splintered Tower Shield", Slots: []string{"Weapon 2"}}
	shield.ID = "Metadata/Items/Armours/Shields/FourShieldStr1"
	quiver := baseItem{Name: "Quiver", Slots: []string{"Weapon 2"}}
	quiver.ID = "Metadata/Items/Armours/Quivers/Example"
	w.Items = []baseItem{bow, shield, quiver}
	call(t, w, "equipItem", row{"slot": "Weapon 1 Swap", "raw": bow.Name})
	call(t, w, "equipItem", row{"slot": "Weapon 2", "raw": shield.Name})
	for _, q := range []row{{"slot": "Weapon 2 Swap", "raw": shield.Name}, {"slot": "Weapon 1", "raw": bow.Name}, {"slot": "Helmet", "raw": "Item Class: Helmets\nUnknown Ring\n+20 to Strength"}} {
		if call(t, w, "inspectItem", q)["compatible"] != false {
			t.Fatal(q)
		}
		if _, err := w.Call(t.Context(), "equipItem", q); err == nil {
			t.Fatal(q)
		}
	}
	call(t, w, "equipItem", row{"slot": "Weapon 2 Swap", "raw": quiver.Name})
}

func TestRefreshCharacterKeepsOnlyCompatiblePlanAndNotes(t *testing.T) {
	w := newSession(t)
	before := w.doc
	p, err := w.PreviewCharacter(t.Context(), json.RawMessage(`{"class":"Warbringer","level":13}`))
	if err != nil {
		t.Fatal(err)
	}
	const marker = "<!-- PoB II progression: YWJj -->"
	xml := strings.Replace(p.XML, "<Notes></Notes>", "<Notes>Мой план</Notes>", 1) + "\n" + marker
	refresh := func(class string) (CharacterPreview, error) {
		data, _ := json.Marshal(row{"build": xml, "data": row{"character": row{"level": 54, "class": class, "name": "private"}}})
		return w.RefreshCharacter(t.Context(), data)
	}
	copy, err := refresh("Warbringer")
	if err != nil || copy.Level != 54 || !strings.Contains(copy.XML, marker) || !strings.Contains(copy.XML, "Мой план") || strings.Contains(copy.XML, "private") {
		t.Fatal(err, copy)
	}
	for _, class := range []string{"Titan", "Witch"} {
		if result, err := refresh(class); err == nil || result.XML != "" {
			t.Fatal(class, err)
		}
	}
	if w.doc != before || w.revision != 1 {
		t.Fatal("Изменена рабочая сборка")
	}
}
