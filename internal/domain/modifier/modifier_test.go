package modifier

import (
	"math"
	"slices"
	"testing"
)

func TestOrderAndRounding(t *testing.T) {
	var list List
	list.Add("Armour", More, 20, "config.1")
	list.Add("Armour", Increase, 25, "tree.1")
	list.Add("Armour", Base, 25, "item.1")
	list.Add("Armour", Increase, -10, "config.2")
	list.Add("Armour", More, -10, "config.3")
	// (76 + 25) × 1,15 × 1,2 × 0,9 = 125,442
	for range 2 {
		a := list.Resolve("Armour", nil)
		if !a.Known || a.Base != 25 || a.Increased != 15 || math.Abs(a.Apply(76, Exact)-125.442) > 1e-9 {
			t.Fatal(a)
		}
		if got := a.Apply(76, Floor); got != 125 {
			t.Fatalf("преждевременное округление, получено %g", got)
		}
		slices.Reverse(list)
	}
}

func TestKnownAndScope(t *testing.T) {
	var list List
	list.Add("Damage.cold", Increase, 0, "tree.1")
	list.Add("Damage.attack", Increase, 40, "tree.2")
	list.Add("Damage", "UNKNOWN", 50, "item.1")
	if list.Resolve("Damage", nil).Known || list.Resolve("Speed", nil).Known {
		t.Fatal("посторонний или неизвестный эффект учтён как нулевой")
	}
	cold := list.Resolve("Damage", Scope{"cold": true})
	if !cold.Known || cold.Increased != 0 || cold.Apply(10, Exact) != 10 {
		t.Fatal("потерян явный ноль", cold)
	}
	list.Add("Damage", More, -100, "config.1")
	if got := list.Resolve("Damage", Scope{"attack": true}); !got.Known || got.Apply(10, Exact) != 0 {
		t.Fatal("нулевой множитель не применён", got)
	}
}
