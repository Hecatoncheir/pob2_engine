package native

import (
	"math"
	"slices"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func TestTreeEffectCoverage(t *testing.T) {
	tree, err := official()
	if err != nil {
		t.Fatal(err)
	}
	if tree.Version != "1.0.1" {
		t.Fatalf("требуется проверка свойств дерева %s", tree.Version)
	}
	for _, n := range tree.Nodes {
		checkEffects(t, n.passive)
	}
	for _, c := range tree.Classes {
		checkOverrides(t, c.Overrides)
		for _, b := range c.Branches {
			checkOverrides(t, b.Overrides)
		}
	}
}

func checkOverrides(t *testing.T, overrides map[int]passive) {
	t.Helper()
	for _, p := range overrides {
		checkEffects(t, p)
	}
}

func checkEffects(t *testing.T, p passive) {
	t.Helper()
	for key := range p.Stats {
		if _, ok := treeEffects[key]; !ok && key != "choice" {
			t.Errorf("%s — нет правила для %q", p.ID, key)
		}
	}
}

func TestTreeSources(t *testing.T) {
	r := warrior(t, 13397)
	if slices.ContainsFunc(r.Modifiers, func(m modifier.Modifier) bool { return m.Source == "tree.13397" }) {
		t.Fatal("выбор характеристики не сделан")
	}
	with, err := Calculate(Plan{Version: 1, Class: "Warrior", Targets: []int{13397}, Choices: map[int]string{13397: "intelligence"}}, "")
	if err != nil {
		t.Fatal(err)
	}
	want := modifier.Modifier{Stat: "Int", Kind: modifier.Base, Source: "tree.13397", Value: 5}
	if !slices.Contains(with.Modifiers, want) || with.Stats["intelligence"] != 5 || with.Totals.Intelligence != 12 {
		t.Fatal(with.Modifiers)
	}
}

func TestDamageScopes(t *testing.T) {
	stats := map[string]float64{"attack": 10, "melee": 20, "spell": 30, "projectile": 40, "elemental": 5, "fire": 6, "physical": 7, "chaos": 8, "attackSpeed": 1, "castSpeed": 2, "skillSpeed": 3}
	for _, tc := range []struct {
		kind, element string
		damage, speed float64
	}{
		{"melee", "physical", 37, 4},
		{"projectileAttack", "fire", 61, 4},
		{"spell", "chaos", 38, 5},
		{"projectileSpell", "cold", 75, 5},
	} {
		tree := Result{Stats: map[string]float64{}}
		tree.addProperties(Node{passive: passive{Stats: stats}})
		h := Hit{Kind: tc.kind, Element: tc.element, Min: 100, Max: 100, Seconds: 1}
		h.appendTo(&tree.Modifiers)
		r, err := Estimate(h.Kind, h.Element, tree.Modifiers)
		if err != nil || math.Abs(r.Average-100-tc.damage) > 1e-9 || r.IncreasedSpeed != tc.speed {
			t.Fatalf("%s %s — %+v, %v", tc.kind, tc.element, r, err)
		}
	}
}

func TestMissingAndZeroDamage(t *testing.T) {
	var mods modifier.List
	mods.Add("Seconds", modifier.Base, 1, "config")
	mods.Add("DamageMin.cold", modifier.Base, 0, "gem")
	if _, err := Estimate("spell", "cold", mods); err == nil {
		t.Fatal("пропущен максимум урона")
	}
	mods.Add("DamageMax.cold", modifier.Base, 0, "gem")
	if r, err := Estimate("spell", "cold", mods); err != nil || r.DPS != 0 {
		t.Fatal(r, err)
	}
}
