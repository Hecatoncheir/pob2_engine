package native

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

type auditCase struct {
	Flags Conditions
	Mods  modifier.List
}

type auditEntry struct {
	Cases                               []auditCase `json:",omitempty"`
	Class, Branch, Key, Name, Kind      string
	Asc, ID, Unknown, Points, AscPoints int
	Lines, Grants, Missing, Issues      []string
	Mods                                modifier.List
	Scenario, Blocked                   bool
}

func auditNode(t *testing.T, tree *tree, c character, id int, flags Conditions) auditEntry {
	return auditChoice(t, tree, c, id, flags, "strength")
}

func auditChoice(t *testing.T, tree *tree, c character, id int, flags Conditions, attribute string) auditEntry {
	v := tree.Nodes[id]
	p := tree.skill(c, id)
	n := auditEntry{Branch: c.selected.Name, ID: id, Key: p.ID, Name: p.Name, Kind: v.Kind, Lines: p.Lines, Blocked: v.Locked}
	if tree.starts[id] || v.Locked {
		return n
	}
	choices := map[int]string{}
	if p.Stats["choice"] > 0 {
		choices[id] = attribute
	}
	r := &Result{Stats: map[string]float64{}, conditions: flags}
	if err := tree.apply(c, []int{c.Start, id}, choices, r); err != nil {
		t.Fatal(id, err)
	}
	if len(r.Nodes) != 1 {
		t.Fatal(id)
	}
	item := r.Nodes[0]
	if item.Unknown != 0 || item.pendingCount() != 0 || len(r.Issues) > 0 {
		t.Errorf("%s %d: %v", p.ID, id, r.Issues)
	}
	if r.Points+r.AscendancyPoints != 0 && v.Free || r.Points+r.AscendancyPoints != 1 && !v.Free {
		t.Fatal(id, r.Points, r.AscendancyPoints)
	}
	n.Scenario = item.scenarioCount() > 0
	n.Issues, n.Grants, n.Unknown, n.Missing = r.Issues, item.Granted, item.Unknown, item.Missing
	n.Points, n.AscPoints = r.Points, r.AscendancyPoints
	for _, m := range r.Modifiers {
		if math.IsNaN(m.Value) || math.IsInf(m.Value, 0) {
			t.Fatal(id, m)
		}
		if m.Source == fmt.Sprintf("tree.%d", id) {
			if len(flags) == 0 && slices.Contains(n.Mods, m) {
				t.Errorf("%s %d — повторное применение %v", p.ID, id, m)
			}
			n.Mods = append(n.Mods, m)
		}
	}
	return n
}

func TestAllPassiveValues(t *testing.T) {
	encoder := auditOutput(t)
	base, err := official()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range slices.Sorted(maps.Keys(base.Classes)) {
		for asc := 0; asc <= len(base.Classes[name].Branches); asc++ {
			if asc > 0 && base.Classes[name].Branches[asc-1].Start == 0 {
				continue
			}
			tree, err := characterTree(name, asc)
			if err != nil {
				t.Fatal(err)
			}
			c, err := tree.character(name, asc)
			if err != nil {
				t.Fatal(err)
			}
			auditReachable(t, tree, c, name)
			auditTree(t, encoder, tree, c, name, asc)
		}
	}
}

// Проверяем действие отдельной позиции без примеси бонусов пути.
// Матрица нужна только для сверки с таблицами клиента.
func auditOutput(t *testing.T) *json.Encoder {
	path := os.Getenv("POB2_TREE_AUDIT")
	if path == "" {
		return json.NewEncoder(io.Discard)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return json.NewEncoder(f)
}

func auditTree(t *testing.T, encoder *json.Encoder, tree *tree, c character, name string, asc int) {
	for _, id := range slices.Sorted(maps.Keys(tree.Nodes)) {
		v := tree.Nodes[id]
		if v.Branch != "" && v.Branch != c.selected.ID {
			continue
		}
		n := auditNode(t, tree, c, id, Conditions{})
		n.Class, n.Asc = name, asc
		n.Cases = auditVariants(t, tree, c, n)
		if !n.hasOutcome() {
			t.Errorf("Нет результата ни при одном проверенном условии для %d %s", id, n.Key)
		}
		if err := encoder.Encode(n); err != nil {
			t.Fatal(err)
		}
	}
}

// Перебираем обе стороны каждого требуемого условия. Это локальные
// проверки правил. Некоторые сочетания невозможны во время боя.
func auditConditions(t *testing.T, tree *tree, c character, id int, missing []string) []auditCase {
	if options, ok := numberedChoices[id]; ok {
		var cases []auditCase
		for i := range options.stats {
			flags := Conditions{fmt.Sprintf("%s%d", options.key, i+1): true}
			cases = append(cases, auditCase{flags, auditNode(t, tree, c, id, flags).Mods})
		}
		return cases
	}
	return auditBranches(t, tree, c, id, Conditions{}, missing)
}

// Составное правило может запросить вторую проверку только после
// выполнения первой. Обходим все такие развилки до конечного эффекта.
func auditBranches(t *testing.T, tree *tree, c character, id int, flags Conditions, missing []string) []auditCase {
	key := missing[0]
	if _, set := flags[key]; set || len(flags) >= 8 {
		t.Fatalf("Узел %d требует отдельной проверки условий %v при %v", id, missing, flags)
	}
	var cases []auditCase
	for _, value := range []bool{false, true} {
		next := maps.Clone(flags)
		next[key] = value
		n := auditNode(t, tree, c, id, next)
		rest := slices.Clone(missing[1:])
		for _, k := range n.Missing {
			if !slices.Contains(rest, k) {
				rest = append(rest, k)
			}
		}
		if len(rest) > 0 {
			cases = append(cases, auditBranches(t, tree, c, id, next, rest)...)
			continue
		}
		cases = append(cases, auditCase{next, n.Mods})
	}
	return cases
}

// Тип оружия обычно задаёт экипировка. В изолированной проверке его
// нужно указать явно, даже когда сборка не требует подсказки об условии.
func auditVariants(t *testing.T, tree *tree, c character, n auditEntry) []auditCase {
	if tree.skill(c, n.ID).Stats["choice"] > 0 {
		return auditAttributes(t, tree, c, n.ID)
	}
	missing := slices.Compact(slices.Sorted(slices.Values(n.Missing)))
	for _, line := range n.Lines {
		for _, rule := range conditionalSuffixes {
			if strings.HasPrefix(rule.suffix, " with ") && strings.HasSuffix(strings.ToLower(line), rule.suffix) && !slices.Contains(missing, rule.key) {
				missing = append(missing, rule.key)
			}
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return auditConditions(t, tree, c, n.ID, missing)
}

func auditAttributes(t *testing.T, tree *tree, c character, id int) []auditCase {
	var out []auditCase
	for _, attr := range []string{"strength", "dexterity", "intelligence", "travelDamage", "travelDefence", "travelCost"} {
		flags := Conditions{attr: true}
		n := auditChoice(t, tree, c, id, flags, attr)
		if len(n.Mods) == 0 {
			t.Fatal(id, attr)
		}
		out = append(out, auditCase{flags, n.Mods})
	}
	return out
}

func (n auditEntry) hasOutcome() bool {
	if n.Blocked || len(n.Lines) == 0 || len(n.Mods)+len(n.Grants) > 0 {
		return true
	}
	return slices.ContainsFunc(n.Cases, func(v auditCase) bool { return len(v.Mods) > 0 })
}

// Проверяем связность, а не одновременную покупку всех узлов.
// Разрешаем только те условия дерева, до которых уже есть маршрут.
func auditReachable(t *testing.T, tree *tree, c character, name string) {
	c.flags = Conditions{}
	requirements := map[int]bool{}
	for _, v := range tree.Nodes {
		if v.QuestFlag != "" {
			c.flags[v.QuestFlag] = true
		}
		for _, id := range v.Requires {
			requirements[id] = true
		}
	}
	if c.selected.ID == "Druid1" {
		requirements[UnseenPath] = true
	}
	starts := c.roots()
	for {
		routes := tree.paths(c, starts)
		previous := len(starts)
		for id := range requirements {
			if _, ok := routes[id]; ok {
				starts = append(starts, id)
				delete(requirements, id)
			}
		}
		if len(starts) == previous {
			verifyRoutes(t, tree, c, name, routes)
			return
		}
	}
}

func verifyRoutes(t *testing.T, tree *tree, c character, name string, routes map[int]trail) {
	for id, v := range tree.Nodes {
		if tree.starts[id] || v.Locked || v.Branch != "" && v.Branch != c.selected.ID {
			continue
		}
		if _, ok := routes[id]; !ok {
			t.Errorf("%s %s — нет маршрута к %d %s", name, c.selected.Name, id, v.Name)
		}
	}
}
