package engine

import (
	"strings"
	"testing"
)

func TestAttributeView(t *testing.T) {
	w := newSession(t)
	checkAttributeView(t, w, 13397, false, "Attribute", "+5 to any Attribute")
	call(t, w, "treeOptions", row{"mode": 2})
	call(t, w, "treeAction", row{"id": 1207, "action": "allocate", "attribute": 1})
	// Промежуточный узел пути ещё не получил характеристику.
	checkAttributeView(t, w, 13397, true, "Attribute", "+5 to any Attribute")
	checkAttributeView(t, w, 1207, true, "Strength", "+5 to Strength")
	call(t, w, "treeAction", row{"id": 13397, "action": "set_attribute", "attribute": 2})
	checkAttributeView(t, w, 13397, true, "Dexterity", "+5 to Dexterity")
	call(t, w, "treeAction", row{"id": 13397, "action": "set_attribute", "attribute": 3})
	saved := call(t, w, "exportBuild", nil)
	call(t, w, "loadBuild", saved)
	checkAttributeView(t, w, 13397, true, "Intelligence", "+5 to Intelligence")
	checkAttributeView(t, w, 1207, true, "Strength", "+5 to Strength")
	call(t, w, "treeAction", row{"id": 13397, "action": "refund"})
	checkAttributeView(t, w, 13397, false, "Attribute", "+5 to any Attribute")
	checkAttributeView(t, w, 1207, false, "Attribute", "+5 to any Attribute")
}

func checkAttributeView(t *testing.T, w *Workbench, id int, allocated bool, name, bonus string) {
	t.Helper()
	tree := call(t, w, "getTreeGeometry", nil)
	icon := "Art/2DArt/SkillIcons/passives/plus" + strings.ToLower(name) + ".png"
	for _, value := range tree["nodes"].([]any) {
		n := value.(row)
		if n["id"] != float64(id) {
			continue
		}
		if n["allocated"] != allocated || n["isAttribute"] != true || n["icon"] != icon || n["name"] != name {
			t.Fatalf("ожидался узел %s, получен %v", name, n)
		}
		tip := call(t, w, "getTreeHover", row{"id": id})["tooltip"].(row)
		lines := tip["lines"].([]any)
		if len(lines) < 2 || lines[0].(row)["text"] != name || lines[1].(row)["text"] != bonus {
			t.Fatalf("подсказка узла %d не отражает выбор %s: %v", id, name, lines)
		}
		return
	}
	t.Fatalf("нет узла %d", id)
}
