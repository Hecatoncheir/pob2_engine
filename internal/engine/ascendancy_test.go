package engine

import "testing"

func TestAscendancyEdits(t *testing.T) {
	w := newSession(t)
	selectAsc := func(id int) { call(t, w, "treeOptions", row{"ascendancy": id}) }
	edit := func(id int, action string) { call(t, w, "treeAction", row{"action": action, "id": id}) }
	selectAsc(1)
	edit(3936, "allocate")
	edit(29323, "allocate")
	checkStat(t, w, "AscendancyPoints", 1)
	checkStat(t, w, "PassivePoints", 1)
	checkStat(t, w, "tree.armourPct", 20)
	saved := call(t, w, "exportBuild", nil)
	edit(3936, "refund")
	checkStat(t, w, "AscendancyPoints", 1)
	call(t, w, "loadBuild", saved)
	edit(29323, "refund")
	checkStat(t, w, "PassivePoints", 1)
	edit(29323, "allocate")
	selectAsc(2)
	checkStat(t, w, "PassivePoints", 1)
	checkStat(t, w, "AscendancyPoints", 0)
	if _, err := w.Call(t.Context(), "treeAction", row{"action": "allocate", "id": 29323}); err == nil {
		t.Fatal("доступна прежняя ветвь")
	}
	selectAsc(0)
	checkStat(t, w, "PassivePoints", 1)
}

func TestHoverText(t *testing.T) {
	w := newSession(t)
	tip := call(t, w, "getTreeHover", row{"id": 3936})["tooltip"].(row)
	lines := tip["lines"].([]any)
	if len(lines) < 2 || lines[1].(row)["text"] != "10% increased Melee Damage" {
		t.Fatal(tip)
	}
}

func TestOverview(t *testing.T) {
	w := newSession(t)
	geometry := call(t, w, "getTreeGeometry", nil)
	roots := map[string]bool{}
	for _, node := range geometry["nodes"].([]any) {
		n := node.(row)
		if n["type"] == "AscendClassStart" {
			roots[n["portrait"].(string)] = true
			if n["allocated"] == true {
				t.Fatal("чужой старт выделен", n)
			}
		}
	}
	if len(roots) != 27 {
		t.Fatal("восхождений", len(roots))
	}
}

func TestHoverRoute(t *testing.T) {
	w := newSession(t)
	preview := call(t, w, "getTreeHover", row{"id": 29323})["tooltip"].(row)
	if preview["origin"] == nil || len(preview["path"].([]any)) != 1 {
		t.Fatal(preview)
	}
	checkStat(t, w, "AscendancyPoints", 0)
	checkStat(t, w, "PassivePoints", 0)
	tip := call(t, w, "getTreeHover", row{"id": 5710})["tooltip"].(row)
	if tip["origin"] == nil || len(tip["path"].([]any)) < 2 {
		t.Fatal(tip)
	}
	checkStat(t, w, "PassivePoints", 0)
	call(t, w, "treeAction", row{"action": "allocate", "id": 5710})
	checkStat(t, w, "PassivePoints", float64(len(tip["path"].([]any))))
}
