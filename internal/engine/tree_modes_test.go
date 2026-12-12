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
