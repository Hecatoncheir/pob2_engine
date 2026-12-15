package engine

import (
	"slices"
	"testing"
)

func TestTreeWeaponSets(t *testing.T) {
	w := newSession(t)
	mode := func(i int) { call(t, w, "treeOptions", row{"mode": i}) }
	take := func(id int) { call(t, w, "treeAction", row{"id": id, "action": "allocate"}) }
	take(3936)
	mode(1)
	take(46325)
	mode(2)
	tip := call(t, w, "getTreeHover", row{"id": 39581})["tooltip"].(row)
	if tip["origin"] == float64(46325) {
		t.Fatal("маршрут второго набора начинается в первом", tip)
	}
	take(38646)
	checkPointCounts(t, w, []any{1., 1., 1., 0.})
	checkStat(t, w, "tree.melee", 20)
	call(t, w, "selectWeaponSet", row{"index": 2})
	checkStat(t, w, "tree.melee", 10)
	saved := call(t, w, "exportBuild", nil)
	call(t, w, "loadBuild", saved)
	model, err := w.doc.Model()
	if err != nil || len(model.Issues) > 0 {
		t.Fatal(model.Issues, err)
	}
	checkPointCounts(t, w, []any{1., 1., 1., 0.})
	call(t, w, "treeAction", row{"id": 3936, "action": "refund"})
	checkPointCounts(t, w, []any{0., 0., 1., 0.})
}

func checkPointCounts(t *testing.T, w *Workbench, want []any) {
	t.Helper()
	report := call(t, w, "getBuildReport", nil)
	if counts := report["pointCounts"].([]any); !slices.Equal(counts, want) {
		t.Fatalf("счётчики %v вместо %v", counts, want)
	}
}

func TestWeaponRouteAndAscendancy(t *testing.T) {
	w := newSession(t)
	call(t, w, "treeOptions", row{"mode": 1})
	call(t, w, "treeAction", row{"id": 46325, "action": "allocate"})
	tip := call(t, w, "getTreeHover", row{"id": 39581})["tooltip"].(row)
	if tip["origin"] != float64(46325) || tip["points"] != 1. {
		t.Fatal(tip)
	}
	call(t, w, "treeOptions", row{"mode": 0})
	tip = call(t, w, "getTreeHover", row{"id": 39581})["tooltip"].(row)
	if tip["origin"] == float64(46325) {
		t.Fatal(tip)
	}
	call(t, w, "treeOptions", row{"mode": 2})
	call(t, w, "treeOptions", row{"ascendancy": 1})
	call(t, w, "treeAction", row{"id": 29323, "action": "allocate"})
	checkPointCounts(t, w, []any{0., 2., 0., 1.})
	checkStat(t, w, "tree.armourPct", 20)
}

func TestThirdWeaponMasteries(t *testing.T) {
	w := newSession(t)
	call(t, w, "treeOptions", row{"class": 3, "ascendancy": 1, "reset": true})
	call(t, w, "treeAction", row{"id": 50042, "action": "allocate"})
	for i, id := range []int{8478, 13437, 32805} {
		call(t, w, "treeOptions", row{"mode": i + 1})
		call(t, w, "treeAction", row{"id": id, "action": "allocate"})
	}
	for i, id := range []int{8478, 13437, 32805} {
		call(t, w, "selectWeaponSet", row{"index": i + 1})
		m, err := w.doc.Model()
		if err != nil || m.WeaponSet != i+1 {
			t.Fatal(err, m.WeaponSet)
		}
		nodes, _ := activeNodes(m)
		if !slices.Contains(nodes, id) {
			t.Fatal(id, nodes)
		}
		for _, node := range nodes {
			if weaponMastery(node) && node != id {
				t.Fatal("Одновременно два мастерства", nodes)
			}
		}
		checkStat(t, w, "Weapon3Points", 0)
	}
	checkStat(t, w, "GloryPerKill", 1)
}

func TestRefundThirdWeaponBranch(t *testing.T) {
	w := newSession(t)
	call(t, w, "treeOptions", row{"class": 3, "ascendancy": 1, "reset": true})
	call(t, w, "treeAction", row{"id": 50042, "action": "allocate"})
	call(t, w, "treeOptions", row{"mode": 3})
	call(t, w, "treeAction", row{"id": 59779, "action": "allocate"})
	checkPointCounts(t, w, []any{0., 0., 0., 2., 1.})
	call(t, w, "selectWeaponSet", row{"index": 3})
	call(t, w, "treeAction", row{"id": 50042, "action": "refund"})
	m, err := w.doc.Model()
	if err != nil || slices.Contains(m.Nodes, 59779) || m.WeaponSet == 3 {
		t.Fatal(err, m.Nodes, m.WeaponSet)
	}
	checkPointCounts(t, w, []any{0., 0., 0., 1.})
	call(t, w, "treeAction", row{"id": 59779, "action": "allocate"})
	checkPointCounts(t, w, []any{1., 0., 0., 1.})
}
