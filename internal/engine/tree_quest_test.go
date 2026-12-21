package engine

import (
	"encoding/json"
	"math"
	"slices"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestQuestTreeRevision(t *testing.T) {
	if !previousSnapshot("5699b7e34667daa80af9b160c8652fccc216349b570746a3601bf06f895e9702") {
		t.Fatal("Не открывается редакция 108")
	}
	const original = "1ed823dcbad23f6bba269494927b871942d0db152138ced8a57a3c184a9ac33c"
	if !previousSnapshot(original) || !previousSnapshot("5a37e63d1dd8d561379233335c9897eb243af8756d469420e7b9374f9ce289d2") || revision() == original {
		t.Fatal("Потеряна совместимость со сборками до учёта QuestFlags")
	}
}

func TestQuestBranches(t *testing.T) {
	w := newSession(t)
	call(t, w, "treeOptions", row{"class": 10, "ascendancy": 3, "reset": true})
	before := readGeometry(t, w)
	checkClosedBranch(t, before)
	for _, id := range []int{60251, 34567} {
		if _, err := w.Call(t.Context(), "treeAction", row{"action": "allocate", "id": id}); err == nil {
			t.Fatal(id)
		}
		if _, err := w.ReadTreeNodeTooltip(t.Context(), w.doc, uint32(id), false, false, ""); err == nil {
			t.Fatal(id)
		}
	}
	call(t, w, "treeAction", row{"id": 34817, "action": "allocate"})
	checkStat(t, w, "tree.chaos", 11)
	call(t, w, "setConfig", row{"values": row{chayulaQuest: true}})
	call(t, w, "treeAction", row{"id": 34567, "action": "allocate"})
	checkStat(t, w, "tree.chaos", 22)
	checkStat(t, w, "AscendancyPoints", 4)
	if len(readGeometry(t, w).Nodes) != len(before.Nodes)+2 {
		t.Fatal("Открылась чужая ветвь")
	}
	call(t, w, "setConfig", row{"values": row{chayulaQuest: false}})
	checkStat(t, w, "tree.chaos", 11)
	checkStat(t, w, "AscendancyPoints", 2)
	if !slices.ContainsFunc(readGeometry(t, w).Nodes, func(n build.TreeGeometryNode) bool { return n.ID == 60251 && n.Disconnected }) {
		t.Fatal("Нельзя вернуть очки")
	}
	for _, id := range []int{34567, 60251} {
		call(t, w, "treeAction", row{"id": id, "action": "refund"})
	}
	if len(readGeometry(t, w).Nodes) != len(before.Nodes) {
		t.Fatal("Закрытая ветвь осталась на дереве")
	}
}

func TestQuestBranchImport(t *testing.T) {
	w := newSession(t)
	for _, tc := range []struct{ class, keys, flag string }{
		{"Acolyte of Chayula", "32771,34817,60251,34567", chayulaQuest},
		{"Ritualist", "22661,30233,30100,38813", ritualistQuest},
	} {
		raw := json.RawMessage(`{"class":"` + tc.class + `","level":90,"passives":{"hashes":[` + tc.keys + `]}}`)
		p, err := w.PreviewCharacter(t.Context(), raw)
		if err != nil {
			t.Fatal(err)
		}
		call(t, w, "loadBuild", row{"xml": p.XML})
		m, err := w.doc.Model()
		if err != nil || m.Config[tc.flag].Value != "true" {
			t.Fatal(tc.class, err, m.Config)
		}
		checkStat(t, w, "AscendancyPoints", 4)
	}
}

func readGeometry(t *testing.T, w *Workbench) build.TreeGeometry {
	t.Helper()
	g, err := w.ReadTreeGeometry(t.Context(), w.doc, false)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func checkClosedBranch(t *testing.T, before build.TreeGeometry) {
	t.Helper()
	count := 0
	hidden := []int{60251, 34567, 30100, 38813}
	for _, n := range before.Nodes {
		if n.ID == 74 && (math.Abs(n.X-1153.55) > .01 || math.Abs(n.Y+666) > .01) {
			t.Fatal("Положение старта не совпадает с привязкой GGG", n)
		}
		if n.Portrait == "classMonk:Class3" {
			count++
		}
		if slices.Contains(hidden, n.ID) {
			t.Fatalf("Виден закрытый узел %d", n.ID)
		}
	}
	if count != 19 {
		t.Fatal(count)
	}
	checkHiddenEdges(t, before.Edges, hidden)
}

func checkHiddenEdges(t *testing.T, edges []build.TreeGeometryEdge, hidden []int) {
	t.Helper()
	for _, e := range edges {
		if slices.Contains(hidden, e.FromNode) || slices.Contains(hidden, e.ToNode) {
			t.Fatal(e)
		}
	}
}

func TestOracleRefundClosedPosition(t *testing.T) {
	w := newSession(t)
	xml := `<PathOfBuilding2><Build className="Druid" ascendClassName="Oracle" level="90"/><Tree><Spec classId="11" ascendClassId="1" nodes="21218" treeVersion="1.0.0"/></Tree></PathOfBuilding2>`
	call(t, w, "loadBuild", row{"xml": xml})
	closed := readGeometry(t, w)
	if !slices.ContainsFunc(closed.Nodes, func(n build.TreeGeometryNode) bool { return n.ID == 21218 && n.Disconnected }) {
		t.Fatal("Потерян выбранный узел Оракула")
	}
	call(t, w, "treeAction", row{"id": 21218, "action": "refund"})
	if len(readGeometry(t, w).Nodes) != len(closed.Nodes)-1 {
		t.Fatal("После возврата узел остался видимым")
	}
}

func TestHiddenTreeProgression(t *testing.T) {
	w := newSession(t)
	call(t, w, "treeOptions", row{"class": 4, "reset": true})
	edit := func(id int, action string) { call(t, w, "treeAction", row{"id": id, "action": action}) }
	visible := func(id int) bool {
		return slices.ContainsFunc(readGeometry(t, w).Nodes, func(n build.TreeGeometryNode) bool { return n.ID == id })
	}
	if visible(10451) || visible(49819) {
		t.Fatal("Видна скрытая ветвь")
	}
	edit(20677, "allocate")
	if !visible(10451) || visible(49819) {
		t.Fatal("Не открылась первая ступень")
	}
	edit(10451, "allocate")
	if !visible(49819) {
		t.Fatal("Не открылась вторая ступень")
	}
	edit(49819, "allocate")
	edit(20677, "refund")
	if visible(10451) || visible(49819) {
		t.Fatal("Ветвь осталась после возврата")
	}
}

func TestOracleAllocation(t *testing.T) {
	w := newSession(t)
	call(t, w, "treeOptions", row{"class": 11, "ascendancy": 1, "reset": true})
	for _, id := range []int{5571, 57242, 3281} {
		call(t, w, "treeAction", row{"id": id, "action": "allocate"})
	}
	m, err := w.doc.Model()
	if err != nil || !slices.Contains(m.Nodes, 57242) {
		t.Fatal(err)
	}
	call(t, w, "treeAction", row{"id": 5571, "action": "refund"})
	m, err = w.doc.Model()
	if err != nil || !slices.Contains(m.Nodes, 57242) || slices.Contains(m.Nodes, 3281) {
		t.Fatal(err)
	}
}
