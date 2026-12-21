// Package native рассчитывает автономный план по данным дерева GGG.
package native

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Дерево GGG и условия открытия из таблиц клиента. См. tool/native_tree.py.
//
//go:embed tree.json.gz
var packed []byte

type passive struct {
	Icon    string             `json:"icon"`
	Lines   []string           `json:"lines,omitempty"`
	ID      string             `json:"id"`
	Name    string             `json:"name"`
	Stats   map[string]float64 `json:"stats"`
	Unknown int                `json:"unknown"`
}

type vertex struct {
	passive
	X, Y              float64
	Kind              string
	Edges, Requires   []int
	Background        string
	Branch, QuestFlag string
	Free, Locked      bool
	Parent            int
}

type character struct {
	ID         int
	Branches   []branch
	extraStart int
	blocked    map[int]bool
	flags      Conditions
	allocated  []int
	selected   branch
	Start      int
	Attributes
	Overrides map[int]passive
}

type tree struct {
	Version  string
	Classes  map[string]character
	Nodes    map[int]vertex
	starts   map[int]bool
	variants map[string][]branch
}

var official = sync.OnceValues(loadTree)

func loadTree() (*tree, error) {
	if clientStatsErr != nil {
		return nil, clientStatsErr
	}
	return unpackTree(packed)
}

func unpackTree(packed []byte) (*tree, error) {
	r, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	var t tree
	if err = json.Unmarshal(data, &t); err != nil {
		return nil, err
	}
	normalizeVertices(t.Nodes)
	t.starts = map[int]bool{}
	t.variants = map[string][]branch{}
	for _, c := range t.Classes {
		t.starts[c.Start] = true
		for _, b := range c.Branches {
			if b.Start > 0 {
				t.starts[b.Start] = true
				t.variants[b.ID] = append(t.variants[b.ID], b)
			}
		}
	}
	return &t, nil
}

func (t *tree) skill(c character, pos int) passive {
	if skill, ok := c.selected.Overrides[pos]; ok {
		return skill
	}
	if skill, ok := c.Overrides[pos]; ok {
		return skill
	}
	return t.Nodes[pos].passive
}

type trail struct {
	parent   int
	distance int
	choices  int
}

// Все вершины одного слоя обрабатываются до следующего слоя.
// Среди равных по длине путей предпочтителен путь с меньшим числом выборов.
func (t *tree) paths(c character, allocated []int) map[int]trail {
	c.allocated = allocated
	seen := make(map[int]trail, len(t.Nodes))
	for _, pos := range allocated {
		seen[pos] = trail{}
	}
	queue := slices.Clone(allocated)
	if c.selected.ID == "Druid1" && slices.Contains(allocated, EntwinedRealities) {
		for _, id := range allocated {
			for _, next := range t.entwined(id) {
				if t.visit(c, seen, id, next) {
					queue = append(queue, next)
				}
			}
		}
	}
	for i := 0; i < len(queue); i++ {
		here := queue[i]
		for _, next := range t.Nodes[here].Edges {
			if t.visit(c, seen, here, next) {
				queue = append(queue, next)
			}
		}
	}
	return seen
}

// Повторное улучшение пути не требует заново ставить вершину в очередь.
func (t *tree) visit(c character, seen map[int]trail, here, next int) bool {
	if t.starts[next] || t.Nodes[next].Locked || !c.available(t.Nodes[next]) || c.blocked[next] {
		return false
	}
	step := trail{here, seen[here].distance + 1, seen[here].choices}
	if t.skill(c, next).Stats["choice"] != 0 {
		step.choices++
	}
	prev, found := seen[next]
	if found && (prev.distance < step.distance || prev.choices <= step.choices) {
		return false
	}
	seen[next] = step
	return !found
}

func (t *tree) allocate(c character, targets []int) ([]int, error) {
	allocated := c.roots()
	for _, target := range targets {
		paths := t.paths(c, allocated)
		if _, ok := paths[target]; !ok || t.starts[target] {
			return nil, fmt.Errorf("позиция %d недоступна на выбранном дереве", target)
		}
		from := len(allocated)
		for pos := target; paths[pos].distance != 0; pos = paths[pos].parent {
			allocated = append(allocated, pos)
		}
		slices.Reverse(allocated[from:])
	}
	return allocated, t.checkChoices(allocated)
}

type Match struct {
	Position int    `json:"position"`
	Name     string `json:"name"`
	Cost     int    `json:"cost"`
}

func (t *tree) search(c character, allocated []int, query string) []Match {
	query = strings.ToLower(strings.TrimSpace(query))
	matches := []Match{}
	for pos, p := range t.paths(c, allocated) {
		if p.distance == 0 {
			continue
		}
		s := t.skill(c, pos)
		if query != strconv.Itoa(pos) && !strings.Contains(strings.ToLower(s.Name+" "+s.ID), query) {
			continue
		}
		matches = append(matches, Match{pos, s.Name, p.distance})
	}
	slices.SortFunc(matches, func(a, b Match) int {
		if a.Cost != b.Cost {
			return a.Cost - b.Cost
		}
		return a.Position - b.Position
	})
	return matches[:min(20, len(matches))]
}

type Node struct {
	ClientEffects []ClientEffect `json:"clientEffects,omitempty"`
	Position      int            `json:"position"`
	passive
	Granted   []string `json:"granted,omitempty"`
	Missing   []string `json:"-"`
	Attribute string   `json:"attribute,omitempty"`
}

func (t *tree) apply(c character, allocated []int, choices map[int]string, r *Result) error {
	r.Modifiers = c.Attributes.modifiers("class." + r.Class)
	// GGG 1.0.0, unlockConstraint узла Sacred Unity. Сам узел
	// бесплатный и не требует отдельного очка в сохранённой сборке.
	if c.selected.ID == "Huntress2" && meetsRequirements(t.Nodes[28254], allocated) && !slices.Contains(allocated, 28254) {
		allocated = append(slices.Clone(allocated), 28254)
	}
	left := maps.Clone(choices)
	effect := t.smallEffect(c, allocated)
	for _, pos := range allocated[1:] {
		if t.starts[pos] {
			continue
		}
		r.count(t.Nodes[pos])
		p := t.skill(c, pos)
		p.Stats = maps.Clone(p.Stats)
		node := Node{Position: pos, passive: p}
		if n := p.Stats["choice"]; n > 0 {
			node.Attribute = choices[pos]
			if err := r.choose(node); err != nil {
				return err
			}
			delete(left, pos)
		}
		t.connectedArmour(&node, allocated, r)
		r.addScaledNode(node, effect, t.Nodes[pos].Kind == "Normal")
	}
	if len(left) > 0 {
		return fmt.Errorf("характеристика указана вне выбранных узлов выбора")
	}
	return nil
}

func (r *Result) choose(node Node) error {
	switch node.Attribute {
	case "":
		r.Issues = append(r.Issues, fmt.Sprintf("Позиция %d — выберите характеристику", node.Position))
	case "strength", "dexterity", "intelligence", "travelDamage", "travelDefence", "travelCost":
		return nil
	default:
		return fmt.Errorf("неизвестная характеристика для позиции %d", node.Position)
	}
	return nil
}

// Величина берётся из действующей версии узла до обхода остальных позиций.
// Порядок выбора узлов в документе не влияет на результат.
func (t *tree) smallEffect(c character, allocated []int) float64 {
	const hulkingForm = 30115
	if !slices.Contains(allocated, hulkingForm) {
		return 0
	}
	node := Node{Position: hulkingForm, passive: t.skill(c, hulkingForm)}
	return node.additional().Resolve("SmallPassiveEffect", nil).Increased
}

func scaleSmall(n *Node, extra modifier.List, pct float64) {
	scale := func(value float64) float64 {
		if math.Trunc(value) == value {
			return math.Trunc(value * (1 + pct/100))
		}
		return value * (1 + pct/100)
	}
	for k, v := range n.Stats {
		n.Stats[k] = scale(v)
	}
	for i, mod := range extra {
		extra[i].Value = scale(mod.Value)
	}
}

func (r *Result) addNode(n Node) { r.addScaledNode(n, 0, false) }

func (r *Result) addScaledNode(n Node, effect float64, small bool) {
	extra := n.effects(r.conditions)
	if small && effect > 0 {
		scaleSmall(&n, extra, effect)
	}
	n.readGrants()
	if n.Unknown > 0 {
		r.Issues = append(r.Issues, fmt.Sprintf("Позиция %d (%s) — не учтено свойств: %d", n.Position, n.Name, n.Unknown))
	}
	r.addProperties(n)
	for _, m := range extra {
		key := bonusKey(m)
		n.Stats[key] += m.Value
		r.Stats[key] += m.Value
	}
	r.Nodes = append(r.Nodes, n)
	r.Modifiers = append(r.Modifiers, extra...)
}

func normalizeVertices(nodes map[int]vertex) {
	// В PassiveSkills это dummy_master_at_arms_warband_required. Точки
	// лишь показывают, где откроются умения выбранного отряда.
	for id, v := range nodes {
		// Вариант multipleChoiceParent уточняет уже оплаченный узел восхождения.
		if v.Parent != 0 {
			v.Free = true
			nodes[id] = v
		}
		if warbandGem(v) != "" {
			v.Locked = false
			nodes[id] = v
		}
		// Пустое гнездо не содержит строки модификатора. Вставленный самоцвет
		// обрабатывается отдельно как предмет соответствующего слота.
		if v.Kind == "Socket" && len(v.Lines) == 0 && len(v.Stats) == 0 && strings.HasPrefix(v.ID, "jewel_slot") {
			v.Unknown = 0
			nodes[id] = v
		}
		if strings.HasPrefix(v.ID, "AscendancyDuelist1BlankNotable") && len(v.Stats) == 0 {
			v.Locked = true
			nodes[id] = v
		}
	}
}
