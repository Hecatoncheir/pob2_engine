package native

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"testing"
)

func TestReferenceConditions(t *testing.T) {
	const line = "40% increased Attack Damage while on Full Life"
	if len(modifier.Additional(line, "item")) != 0 {
		t.Fatal("Условие стало постоянным свойством")
	}
	for _, tc := range []struct {
		flags   Conditions
		missing int
		damage  float64
	}{
		{Conditions{}, 1, 0}, {Conditions{"notFullLife": true}, 0, 0}, {Conditions{"notFullLife": false}, 0, 40},
	} {
		node := Node{Position: 56453, Unknown: 1, Lines: []string{line}}
		mods := node.effects(tc.flags)
		if len(node.Missing) != tc.missing || node.Unknown != 0 || mods.Resolve("Damage", modifier.Scope{"attack": true}).Increased != tc.damage || mods.Resolve("Damage", modifier.Scope{"spell": true}).Known {
			t.Fatal(node.Missing, mods)
		}
	}
}

func TestReferenceReduction(t *testing.T) {
	n := Node{Position: 30562, Unknown: 2, Lines: []string{"25% reduced effect of Curses on you", "25% reduced effect of Curses on you if moving"}}
	v := n.effects(Conditions{}).Resolve("CurseEffectOnSelf", nil)
	if v.Increased != -25 || n.Unknown != 1 {
		t.Fatal(v, n.Unknown)
	}
}

func TestConditionalModifiersScopedAndSingle(t *testing.T) {
	for _, on := range []bool{false, true} {
		n := Node{Position: 19104}
		n.Lines = []string{"30% increased Parry Damage", "30% increased Evasion Rating while Parrying", "12% increased Magnitude of Chill you inflict", "Unsupported"}
		n.Unknown = 4
		m := n.effects(Conditions{"parrying": on, "linkedHazard": true, "dagger": true})
		if n.Unknown != 1 || m.Resolve("Evasion", nil).Known != on || m.Resolve("ChillMagnitude", nil).Increased != 12 || m.Resolve("ParryDamage", nil).Increased != 30 {
			t.Fatal(n.Unknown, m)
		}
	}
}

func TestShieldAndQuiverBonuses(t *testing.T) {
	var r Result
	r.Modifiers.Add("ShieldItemArmour", modifier.Base, 40, "item")
	r.Modifiers.Add("Armour", modifier.Base, 100, "item")
	r.Modifiers.Add("Armour", modifier.Increase, 50, "passive")
	r.Modifiers.Add("ShieldDefences", modifier.Increase, 25, "passive")
	r.Modifiers.Add("QuiverEffect", modifier.Increase, 20, "passive")
	r.Modifiers.Add("Dex", modifier.Base, 20, "item.1.Weapon 2.quiver.base")
	r.Modifiers.Add("Dex", modifier.Base, 10, "item.2.Ring 1.base")
	r.totals(nil)
	if r.Totals.Armour != 160 || r.Totals.Attributes.Dexterity != 34 {
		t.Fatal(r.Totals)
	}
}

func TestParryImmunity(t *testing.T) {
	for _, active := range []bool{false, true} {
		node := Node{Position: 15030}
		node.Lines = []string{"Cannot be Critically Hit while Parrying"}
		node.Unknown = 1
		mods := node.effects(Conditions{"parrying": active})
		if node.Unknown != 0 || mods.Resolve("CannotTakeCritical", nil).Known != active {
			t.Fatal(node, mods)
		}
	}
}
