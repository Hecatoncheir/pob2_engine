package native

import (
	"math"
	"slices"
	"testing"
)

func warrior(t *testing.T, targets ...int) *Result {
	t.Helper()
	r, err := Calculate(Plan{Version: 1, Class: "Warrior", Targets: targets}, "")
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestAllClasses(t *testing.T) {
	data, err := official()
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Classes) != 10 || len(data.Nodes) != 4804 {
		t.Fatal("неожиданный объём дерева")
	}
	for name, c := range data.Classes {
		paths := data.paths(c, []int{c.Start})
		if len(paths) < 100 {
			t.Errorf("%s — нет выходов из старта", name)
		}
		checkOtherStarts(t, data, c, paths)

	}
}

func checkOtherStarts(t *testing.T, data *tree, c character, paths map[int]trail) {
	t.Helper()
	for other := range data.starts {
		if _, ok := paths[other]; ok && other != c.Start {
			t.Errorf("доступен чужой старт %d", other)
		}
	}
}

func TestWarrior(t *testing.T) {
	r := warrior(t, 5710, 5710, 46325)
	if r.Status != "complete" || r.Points != 5 || r.Totals.Strength != 25 || r.Stats["melee"] != 36 || r.Stats["stunPct"] != 40 {
		t.Fatalf("%+v", r)
	}
	if r.Nodes[4].ID != "warrior_class_start31" {
		t.Fatal("не применена замена класса")
	}
	r.Nodes[4].Stats["strength"] = 90
	if warrior(t, 5710).Totals.Strength != 25 {
		t.Error("результат изменил дерево")
	}
}

func TestDefence(t *testing.T) {
	p := Plan{Version: 1, Class: "Warrior", Targets: []int{7721}, Base: Base{Armour: 100}}
	r, err := Calculate(p, "Brutal")
	if err != nil {
		t.Fatal(err)
	}
	if r.Points != 5 || r.Status != "complete" || r.Totals.Armour != 161 || r.Stats["regenPct"] != 0.9 {
		t.Fatalf("%+v", r)
	}
	if len(r.Matches) == 0 || r.Matches[0].Position != 5710 || r.Matches[0].Cost != 4 {
		t.Error(r.Matches)
	}
}

func TestChoicesAndUnsupported(t *testing.T) {
	r := warrior(t, 13397)
	if r.Status != "partial" || len(r.Issues) != 1 || r.Totals.Strength != 15 {
		t.Fatal(r)
	}
	p := Plan{Version: 1, Class: "Warrior", Targets: []int{13397}, Choices: map[int]string{13397: "intelligence"}}
	r, err := Calculate(p, "")
	if err != nil || r.Status != "complete" || r.Totals.Intelligence != 12 {
		t.Fatal(r, err)
	}
	r = warrior(t, 5710, 7721)
	if r.Status != "complete" || !slices.ContainsFunc(r.Nodes, func(n Node) bool { return n.Position == 32416 && n.Unknown == 0 }) {
		t.Fatal(r)
	}
	if r.Stats["armourPct"] != 45 {
		t.Fatal("локальный бонус ошибочно применён ко всей броне")
	}
}

func TestHitFilters(t *testing.T) {
	h := Hit{Kind: "projectileSpell", Element: "cold", Min: 100, Max: 100, Seconds: 2, IncreasedSpeed: 10, MoreDamage: []float64{20, -10}}
	stats := map[string]float64{"attack": 200, "melee": 50, "spell": 10, "cold": 20, "fire": 100, "elemental": 30, "projectile": 40, "castSpeed": 15, "attackSpeed": 80}
	tree := Result{Stats: map[string]float64{}}
	tree.addProperties(Node{passive: passive{Stats: stats}})
	h.appendTo(&tree.Modifiers)
	r, err := Estimate(h.Kind, h.Element, tree.Modifiers)
	if err != nil {
		t.Fatal(err)
	}
	if r.IncreasedDamage != 100 || r.IncreasedSpeed != 25 || math.Abs(r.DPS-135) > 1e-8 {
		t.Fatal(r)
	}
}

func TestInvalidInput(t *testing.T) {
	for _, plan := range []Plan{
		{}, {Version: 1, Class: "Unknown"},
		{Version: 1, Class: "Warrior", Targets: []int{63710}},
		{Version: 1, Class: "Warrior", Targets: []int{47175}},
		{Version: 1, Class: "Warrior", Choices: map[int]string{5710: "strength"}},
		{Version: 1, Class: "Warrior", Hit: &Hit{Kind: "spell", Element: "cold", Seconds: 0}},
		{Version: 1, Class: "Warrior", Hit: &Hit{Kind: "spell", Element: "cold", Seconds: 1, CritChance: 101}},
	} {
		if _, err := Calculate(plan, ""); err == nil {
			t.Errorf("принят неверный план %+v", plan)
		}
	}
}
