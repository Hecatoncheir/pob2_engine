package engine

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func TestDisconnectedWeaponPaths(t *testing.T) {
	w := newSession(t)
	xml := call(t, w, "exportBuild", nil)["xml"].(string)
	raw := strings.Replace(xml, `nodes="47175"`, `nodes="47175,46325"`, 1)
	call(t, w, "loadBuild", row{"xml": raw})
	checkStat(t, w, "PassivePoints", 0)
	geometry, err := w.ReadTreeGeometry(t.Context(), w.doc, false)
	if err != nil || !slices.ContainsFunc(geometry.Nodes, func(n build.TreeGeometryNode) bool { return n.ID == 46325 && n.Disconnected }) {
		t.Fatalf("отсоединение не передано в геометрии, ошибка %v", err)
	}
	report := call(t, w, "getBuildReport", nil)
	if report["disconnectedNodes"].([]any)[0] != 46325.0 {
		t.Fatal("нет диагностики")
	}
	if _, ok := report["stats"].(row)["tree.melee"]; ok {
		t.Fatal("учтён отсоединённый узел")
	}
	call(t, w, "treeAction", row{"id": 46325, "action": "refund"})
	call(t, w, "treeAction", row{"id": 46325, "action": "allocate"})
	checkStat(t, w, "tree.melee", 20)
	m, err := w.doc.Model()
	if err != nil {
		t.Fatal(err)
	}
	m.PassiveAllocations = map[string]build.TreeAllocationMode{"3936": build.AllocationWeaponSet1, "46325": build.AllocationWeaponSet2}
	m.WeaponSet = 2
	r := modelResult(t, w, m)
	checkWarning(t, r, "tree.46325")
	checkValues(t, r, map[string]float64{"Weapon1Points": 1, "Weapon2Points": 0, "CommonPoints": 0})
	delete(m.PassiveAllocations, "46325")
	checkWarning(t, modelResult(t, w, m), "tree.46325")
}

func TestFuturePointsAndTooltip(t *testing.T) {
	w := newSession(t)
	call(t, w, "createBuild", row{"classId": 6, "level": 1})
	tip := call(t, w, "getTreeHover", row{"id": 46325, "compare": true})["tooltip"]
	data, _ := json.Marshal(tip)
	for _, s := range []string{"Только узел", "Весь путь", "Ближний бой, %  +10", "Ближний бой, %  +20"} {
		if !strings.Contains(string(data), s) {
			t.Fatal(string(data))
		}
	}
	checkStat(t, w, "PassivePoints", 0)
	call(t, w, "treeAction", row{"id": 46565, "action": "allocate"})
	checkStat(t, w, "CommonPointsExcess", 23)
	call(t, w, "setConfig", row{"values": row{"weaponPassives": 24.0, "ascendancyTrials": 3.0}})
	checkStat(t, w, "Weapon2PointsRemaining", 1)
	checkStat(t, w, "CommonPointsRemaining", 1)
	checkStat(t, w, "AscendancyPointsLimit", 6)
}

func TestItemIdentityAndDefence(t *testing.T) {
	w := newSession(t)
	w.Items = []baseItem{
		{Name: "Iron Ring", RU: "Железное кольцо", Slots: []string{"Ring 1", "Ring 2"}, Item: clientmeta.Item{ID: "Ring1"}},
		{Name: "Helm", RU: "Шлем", Slots: []string{"Helmet"}, Defence: [3]float64{100, 20, 0}},
	}
	for _, raw := range []string{"Iron Ring of the Bear", "Магическое железное кольцо медведя", "Item Class: Rings\nUnknown\n+15 to Strength"} {
		if _, err := w.Call(t.Context(), "equipItem", row{"slot": "Helmet", "raw": raw}); err == nil {
			t.Fatal(raw)
		}
	}
	call(t, w, "equipItem", row{"slot": "Helmet", "raw": "Helm\nQuality: +20%\n+10 to Armour\n50% increased Armour and Evasion Rating"})
	checkStat(t, w, "ArmourBase", 198)
	checkStat(t, w, "EvasionBase", 43)
	call(t, w, "setCustomMods", row{"text": "20% increased Armour\n+20 to maximum Energy Shield\n50% increased maximum Energy Shield"})
	checkStat(t, w, "Armour", 237.6)
	checkStat(t, w, "EnergyShield", 30)
	call(t, w, "equipItem", row{"slot": "Helmet", "raw": "Шлем\nБроня: 198 (увеличено)\nКачество: +20%\n+10 к броне\n50% увеличение брони"})
	checkStat(t, w, "ArmourBase", 198)
}

func TestRequirementsAndAmbiguousBase(t *testing.T) {
	w := newSession(t)
	w.Items = []baseItem{
		{Name: "Helm", Slots: []string{"Helmet"}, Item: clientmeta.Item{ID: "first", Requires: [3]int{19}}},
		{Name: "Helm", Slots: []string{"Helmet"}, Item: clientmeta.Item{ID: "second", Requires: [3]int{15}}},
	}
	for _, raw := range []string{"Helm", "Helm\nBase ID: first\n+10 to Strength", "Helm\nBase ID: missing", "Helm\nBase ID: second\nLevel: 23"} {
		if _, err := w.Call(t.Context(), "equipItem", row{"slot": "Helmet", "raw": raw}); err == nil {
			t.Fatal(raw)
		}
	}
	call(t, w, "equipItem", row{"slot": "Helmet", "raw": "Helm\nBase ID: second"})
}

func TestAlternateHit(t *testing.T) {
	w := modifierBuild(t)
	choose := func(id int) { call(t, w, "selectMainSkill", row{"control": "statSets", "id": id}) }
	choose(2)
	// Взрыв на уровне 10 имеет границы 62 и 93. Одинаковые множители для обоих вариантов.
	checkStat(t, w, "HitDPS", 88.261488*77.5/47)
	xml := call(t, w, "exportBuild", nil)
	call(t, w, "loadBuild", xml)
	checkStat(t, w, "HitDPS", 88.261488*77.5/47)
	if _, err := w.Call(t.Context(), "selectMainSkill", row{"control": "statSets", "id": 3}); err == nil {
		t.Error("выбран неподдерживаемый вариант")
	}
	choose(1)
	checkStat(t, w, "HitDPS", 88.261488)
}

func TestCharacterTreeImport(t *testing.T) {
	w := newSession(t)
	xml, err := w.GenerateCharacter(t.Context(), json.RawMessage(`{"class":"Warrior","ascendancy":"Warbringer","passives":[3936],"level":22}`))
	if err != nil {
		t.Fatal(err)
	}
	call(t, w, "loadBuild", row{"xml": xml})
	checkStat(t, w, "tree.melee", 10)
	m, err := w.doc.Model()
	if err != nil || m.Ascendancy != "Warbringer" {
		t.Fatal(m.Ascendancy, err)
	}
	for _, raw := range []string{`{"class":"Warrior","level":22,"ascendancy":"Lich"}`, `{"class":"Warrior","level":22,"passives":[46325]}`} {
		if _, err := w.GenerateCharacter(t.Context(), json.RawMessage(raw)); err == nil {
			t.Fatal(raw)
		}
	}
}
