package native

import (
	"slices"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Покрытие после разбора в Go отличается от покрытия исходного экспорта,
// которое проверяет tool/check_tree.py. Пустые позиции проверяем отдельно.
type bonusCoverage struct {
	lines, resolved, partial int
}

func (c *bonusCoverage) check(t *testing.T, p passive) {
	t.Helper()
	if len(p.Lines) == 0 {
		return
	}
	n := Node{passive: p}
	mods := n.additional()
	count := p.Unknown - n.Unknown
	if count == 0 {
		return
	}
	c.lines += count
	if n.Unknown > 0 {
		c.partial++
	} else {
		c.resolved++
	}
	checkDuplicates(t, p, mods)
}

func checkDuplicates(t *testing.T, p passive, mods modifier.List) {
	t.Helper()
	for _, m := range mods {
		for key := range p.Stats {
			if effect := treeEffects[key]; effect.Stat == m.Stat && effect.Kind == m.Kind {
				t.Errorf("%s — возможный повтор %s", p.ID, key)
			}
		}
	}
}

func TestBonusCoverage(t *testing.T) {
	tree, err := official()
	if err != nil {
		t.Fatal(err)
	}
	var main, asc, overrides bonusCoverage
	for _, v := range tree.Nodes {
		if v.Branch == "" {
			main.check(t, v.passive)
		} else {
			asc.check(t, v.passive)
		}
	}
	for _, c := range tree.Classes {
		for _, v := range c.Overrides {
			overrides.check(t, v)
		}
		for _, b := range c.Branches {
			for _, v := range b.Overrides {
				overrides.check(t, v)
			}
		}
	}
	if main != (bonusCoverage{2442, 1846, 286}) || asc != (bonusCoverage{180, 135, 26}) || overrides != (bonusCoverage{99, 72, 13}) {
		t.Errorf("Изменилось покрытие свойств дерева GGG %s %v %v %v", tree.Version, main, asc, overrides)
	}
	t.Logf("Основное дерево %+v, восхождения %+v, замены %+v", main, asc, overrides)
}

func TestBonusSourcesAndUnknown(t *testing.T) {
	n := Node{Position: 42, passive: passive{
		Stats: map[string]float64{"spell": 8}, Unknown: 2,
		Lines: []string{"8% increased Spell Damage", "Minions have 4% increased Attack and Cast Speed", "40% increased Movement Speed while moving"},
	}}
	r := &Result{Stats: map[string]float64{}}
	r.addNode(n)
	if len(r.Issues) != 1 || r.Nodes[0].Unknown != 1 || len(r.Modifiers) != 3 {
		t.Fatal(r.Issues, r.Nodes, r.Modifiers)
	}
	for _, stat := range []string{"MinionAttackSpeed", "MinionCastSpeed"} {
		if !slices.Contains(r.Modifiers, modifier.Modifier{Stat: stat, Kind: modifier.Increase, Value: 4, Source: "tree.42"}) {
			t.Fatal(r.Modifiers)
		}
	}
}

func TestMinionPower(t *testing.T) {
	all, err := Conditions{}.Impacts("Witch", 0, nil, nil, "minionDamagePct", 0)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(all, func(v Impact) bool { return v.ID == 3823 })
	if i < 0 || all[i].Value != 20 {
		t.Fatal("Не учтена замена пассива Ведьмы")
	}
}

func TestTemporaryMinionLimitOnce(t *testing.T) {
	tree, err := official()
	if err != nil {
		t.Fatal(err)
	}
	n := Node{Position: 47420, passive: tree.Nodes[47420].passive}
	mods := n.effects(nil)
	if mods.Resolve("TemporaryMinionLimit", nil).Base != 2 || mods.Resolve("MinionDuration", nil).Increased != 20 {
		t.Fatal("Предел и длительность от узла должны учитываться один раз", mods)
	}
}
