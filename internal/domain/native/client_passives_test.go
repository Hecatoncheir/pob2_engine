package native

import (
	"maps"
	"slices"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Покрытие фиксируем для всего снимка, включая классовые замены.
// Для новой лиги тест должен показать конкретную строку, требующую разбора.
func TestClientScan(t *testing.T) {
	tree, err := oracleTree()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	nodes, lines := 0, 0
	tree.visitPassives(func(group string, pos int, variant string, p passive) {
		n := coverageNode(pos, p, Conditions{})
		if len(p.Lines) > 0 && n.Unknown != 0 {
			t.Errorf("%s %d %s — %d пропусков в %q", group, pos, variant, n.Unknown, n.Lines)
		}
		if len(n.ClientEffects) == 0 {
			return
		}
		nodes++
		lines += len(n.ClientEffects)
		for _, e := range n.ClientEffects {
			if len(e.Stats) == 0 || !slices.Contains(p.Lines, e.Line) {
				t.Fatalf("Узел %d — %+v", pos, e)
			}
			for id := range e.Stats {
				seen[id] = true
			}
		}
	})
	if nodes != 758 || lines != 872 {
		t.Fatal(nodes, lines)
	}
	for id := range clientRules {
		if !seen[id] {
			t.Errorf("Правило вне снимка %s", id)
		}
	}
	for _, mode := range []string{"default", "traps", "daggers"} {
		page, err := ListCoverage(CoverageQuery{Mode: mode})
		if err != nil || page.Total != 0 || page.Entries == nil {
			t.Fatal(mode, page, err)
		}
	}
}

func TestClientExactMatch(t *testing.T) {
	tree, _ := official()
	p := tree.Nodes[4547].passive
	fresh := coverageNode(4547, p, Conditions{})
	if fresh.Unknown != 0 || !slices.Contains(fresh.Missing, "fiveRed") {
		t.Fatal(fresh)
	}
	p.Lines = slices.Clone(p.Lines)
	p.Lines[1] += " with a new condition"
	changed := coverageNode(4547, p, Conditions{"fiveRed": true})
	if changed.Unknown != 1 || len(changed.ClientEffects) != 0 {
		t.Fatal(changed)
	}
	p = tree.Nodes[4547].passive
	p.ID = "different"
	if n := coverageNode(4547, p, Conditions{"fiveRed": true}); n.Unknown != 1 {
		t.Fatal(n)
	}
}

func TestClientCompoundOverride(t *testing.T) {
	q := CoverageQuery{Kind: "all", Group: "branches", Query: "2877"}
	page, err := ListCoverage(q)
	if err != nil || page.Total != 1 {
		t.Fatal(page, err)
	}
	n := page.Entries[0]
	if n.Variant != "Witch3" || n.Unparsed != 0 || len(n.ClientEffects) != 3 {
		t.Fatal(n)
	}
	for _, effect := range n.ClientEffects {
		if effect.Pending {
			t.Fatal(effect)
		}
	}
	clear(n.ClientEffects[0].Stats)
	again, _ := ListCoverage(q)
	if len(again.Entries[0].ClientEffects[0].Stats) == 0 {
		t.Fatal("Чтение отчёта изменило каталог")
	}
}

func TestClientModifiers(t *testing.T) {
	tree, _ := official()
	for _, tc := range []struct {
		pos   int
		key   string
		flags Conditions
		scope modifier.Scope
		value float64
	}{
		{4547, "FireResistMax", Conditions{"fiveRed": true}, nil, 2},
		{4547, "FireResistMax", Conditions{"fiveRed": false}, nil, 0},
		{16691, "Damage", Conditions{"leechingLife": false}, nil, 0},
		{16691, "Damage", Conditions{"leechingLife": true}, nil, 15},
		{61441, "Speed", Conditions{"sword": true}, modifier.Scope{"attack": true}, 3},
		{61441, "Speed", Conditions{"sword": false}, modifier.Scope{"attack": true}, 0},
		{61441, "Speed", Conditions{"sword": true}, modifier.Scope{"spell": true}, 0},
		{38398, "Damage", Conditions{"heraldSkill": true}, nil, -30},
		{38398, "CritChance", Conditions{"heraldSkill": true}, nil, 8},
		{38398, "CritChance", Conditions{"heraldSkill": false}, nil, 0},
		{10783, "SwordStrikeRange", Conditions{}, nil, .1},
		{34316, "StunBuildup", Conditions{"quarterstaff": true}, nil, 30},
		{34316, "FreezeBuildup", Conditions{"quarterstaff": true}, nil, 30},
		{34316, "Armour", Conditions{"quarterstaff": false}, nil, 0},
	} {
		n := Node{Position: tc.pos, passive: tree.Nodes[tc.pos].passive}
		v := n.effects(tc.flags).Resolve(tc.key, tc.scope)
		if v.Base+v.Increased != tc.value {
			t.Errorf("%d %s %v — %+v", tc.pos, tc.key, tc.flags, v)
		}
	}
}

func TestClientScaling(t *testing.T) {
	tree, _ := official()
	for _, flags := range []Conditions{{}, {"dagger": true}, {"linkedHazard": true}, {"linkedHazard": true, "dagger": true}} {
		r := Result{Stats: map[string]float64{}, conditions: flags}
		for _, pos := range []int{31172, 16618, 54031, 59720, 53185, 52764} {
			p := tree.Nodes[pos].passive
			p.Stats = maps.Clone(p.Stats)
			r.addNode(Node{Position: pos, passive: p})
		}
		var list modifier.List
		for k, v := range map[string]float64{"Str": 14, "Int": 19, "Dex": 247, "Evasion": 100, "BodyBaseEvasion": 70, "CurrentRage": 55} {
			list.Add(k, modifier.Base, v, "fixture")
		}
		r.totals(list)
		for key, want := range map[string]float64{"LifeBonus": 61, "StunThreshold": 247, "EvasionFromBody": 70} {
			if got := r.Modifiers.Resolve(key, nil).Base; got != want {
				t.Errorf("%v %s — %g", flags, key, got)
			}
		}
		if r.Modifiers.Resolve("Evasion", nil).Increased != 6 || r.Modifiers.Resolve("Speed", modifier.Scope{"attack": true}).Increased != 12 || r.Modifiers.Resolve("Damage", modifier.Scope{"spell": true}).Increased != 66 {
			t.Fatal(flags, r.Modifiers)
		}
	}
}

func TestClientGapsRemainVisible(t *testing.T) {
	tree, _ := official()
	n := coverageNode(28613, tree.Nodes[28613].passive, Conditions{})
	if n.Unknown != 0 || n.pendingCount() != 0 || n.ClientEffects[0].Stats["warcries_have_minimum_10_power"] != 20 {
		t.Fatal(n)
	}
	r := Result{Nodes: []Node{{ClientEffects: []ClientEffect{{Pending: true, Line: "unknown"}}}}}
	r.reportClientIssues()
	if len(r.Issues) != 1 {
		t.Fatal(r.Issues)
	}
	grant := coverageNode(1226, tree.Nodes[1226].passive, Conditions{})
	if grant.Unknown != 0 || !slices.Equal(grant.Granted, []string{"Scapegoat"}) {
		t.Fatal(grant)
	}
}

func TestClientShockAndBleed(t *testing.T) {
	d := SkillDamage{Stats: map[string]float64{"PhysicalAverage": 100, "ColdAverage": 50, "LightningAverage": 10, "HitChance": 100}, Target: Target{Chance: map[string]float64{"Bleed": 100}}}
	d.Mods.Add("AllShock", modifier.Base, 1, "tree")
	if d.ShockBase() != 160 {
		t.Fatal(d.ShockBase())
	}
	d.Mods.Add("NoLightningShock", modifier.Base, 1, "tree")
	if d.ShockBase() != 150 {
		t.Fatal(d.ShockBase())
	}
	d.Mods.Add("CrimsonAssault", modifier.Base, 1, "tree")
	d.Mods.Add("BleedDuration", modifier.Increase, 50, "tree")
	d.Mods.Add("BleedMagnitude", modifier.Increase, 20, "tree")
	bleed := d.bleed(100, 5)
	if bleed.seconds != 1.5 || bleed.magnitude < 1.7999 || bleed.magnitude > 1.8001 {
		t.Fatal(bleed)
	}
}
