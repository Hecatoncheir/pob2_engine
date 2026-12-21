package native

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const SourceSHA256 = "765bcfa6f95d7361d8f0dbd820a38b32fe0a02ecf616bfbac75eba4b8e0f5966"

type Class struct {
	ID, Start int
	Name      string
	Attributes
	Ascensions   []string
	AscendStarts []int
}
type Position struct {
	BranchName, ParentName, QuestFlag string
	ID                                int
	X, Y                              float64
	Name, Kind, Icon                  string
	Choice                            bool
	Lines                             []string
	Edges, Requires                   []int
	Branch, Portrait, Background      string
	Preview                           bool
	SourceID                          int
	Locked, Free                      bool
}

func Classes() ([]Class, error) {
	t, err := official()
	if err != nil {
		return nil, err
	}
	var out []Class
	for name, c := range t.Classes {
		class := Class{ID: c.ID, Start: c.Start, Name: name, Attributes: c.Attributes}
		for _, a := range c.Branches {
			class.Ascensions = append(class.Ascensions, a.Name)
			class.AscendStarts = append(class.AscendStarts, a.Start)
		}
		out = append(out, class)
	}
	slices.SortFunc(out, func(a, b Class) int { return a.ID - b.ID })
	return out, nil
}

func Positions(name string, asc int) ([]Position, error) {
	return positions(name, asc, false)
}
func CatalogPositions() ([]Position, error) {
	return positions("", 0, true)
}
func positions(name string, asc int, all bool) ([]Position, error) {
	t, err := official()
	if err != nil {
		return nil, err
	}
	var c character
	if !all {
		c, err = t.character(name, asc)
		if err != nil {
			return nil, err
		}
	}
	out := make([]Position, 0, len(t.Nodes))
	for _, id := range slices.Sorted(maps.Keys(t.Nodes)) {
		if all || c.available(t.Nodes[id]) {
			out = append(out, t.position(c, id))
		}
	}
	if !all {
		t.trimEdges(out, c, nil)
	}
	return out, nil
}

func Path(name string, asc int, nodes []int, target int) ([]int, error) {
	t, err := allocatedTree(name, asc, nodes)
	if err != nil {
		return nil, err
	}
	c, err := t.character(name, asc)
	if err != nil {
		return nil, err
	}
	route, err := t.route(c, nodes, target)
	return route.Nodes, err
}

type Route struct {
	Origin, Points int
	Nodes          []int
}

func (t *tree) route(c character, nodes []int, target int) (Route, error) {
	paths := t.paths(c, t.origins(c, nodes))
	if _, ok := paths[target]; !ok {
		return Route{}, fmt.Errorf("нет пути к узлу %d", target)
	}
	r := Route{Origin: target}
	for paths[r.Origin].distance > 0 {
		r.Nodes = append(r.Nodes, r.Origin)
		if !t.Nodes[r.Origin].Free {
			r.Points++
		}
		r.Origin = paths[r.Origin].parent
	}
	slices.Reverse(r.Nodes)
	return r, t.checkChoices(append(slices.Clone(nodes), r.Nodes...))
}

// Для открытой сборки учитываем ровно выделенные узлы, включая выбор атрибутов.
func Allocated(name string, asc int, nodes []int, choices map[int]string, extra modifier.List) (*Result, error) {
	return AllocatedWithConditions(name, asc, nodes, choices, extra, nil)
}

func AllocatedWithConditions(name string, asc int, nodes []int, choices map[int]string, extra modifier.List, conditions Conditions) (*Result, error) {
	t, err := allocatedTree(name, asc, nodes)
	if err != nil {
		return nil, err
	}
	c, err := t.character(name, asc)
	if err != nil {
		return nil, err
	}
	r := &Result{conditions: conditions, Tree: t.Version, Stats: map[string]float64{}, Class: name, Start: c.Start}
	c.flags = conditions
	ids := t.validNodes(c, nodes, r)
	if err := t.checkChoices(ids); err != nil {
		return nil, err
	}
	if err := t.apply(c, ids, choices, r); err != nil {
		return nil, err
	}
	r.totals(extra)
	if conditions == nil {
		r.reportClientIssues()
	}
	return r, nil
}

func (t *tree) validNodes(c character, nodes []int, r *Result) []int {
	c.allocated = nodes
	ids := []int{c.Start}
	for _, n := range nodes {
		if n == c.Start || n == c.selected.Start {
			continue
		}
		if v, ok := t.Nodes[n]; !ok || t.starts[n] || !c.available(v) || v.Locked {
			r.Issues = append(r.Issues, fmt.Sprintf("Узел %d недоступен на выбранном дереве", n))
			continue
		}
		ids = append(ids, n)
	}
	return ids
}

// Impact показывает вклад свойства самого узла и всего кратчайшего пути.
// Это сумма модификаторов из дерева, до применения к экипировке.
type Impact struct {
	ID, Distance int
	Name, Kind   string
	Taken        bool
	Value, Total float64
}

func (flags Conditions) Impacts(name string, asc int, nodes []int, choices map[int]string, stat string, limit int) ([]Impact, error) {
	return flags.RouteImpacts(name, asc, nodes, choices, stat, limit, nil)
}

func (flags Conditions) RouteImpacts(name string, asc int, nodes []int, choices map[int]string, stat string, limit int, blocked map[int]bool) ([]Impact, error) {
	routes, err := flags.PowerRoutes(name, asc, nodes, blocked, limit)
	if err != nil {
		return nil, err
	}
	t, _ := allocatedTree(name, asc, nodes)
	c, _ := t.character(name, asc)
	raw := t.impactValue(c, choices, stat, flags)
	value := cachedImpact(raw)
	result := []Impact{}
	for _, r := range routes {
		own := value(r.ID)
		item := Impact{ID: r.ID, Distance: r.Points, Name: r.Name, Kind: r.Kind, Taken: len(r.Nodes) == 0, Value: own, Total: own}
		for _, n := range r.Nodes {
			if n != r.ID {
				item.Total += value(n)
			}
		}
		if own != 0 || item.Total != 0 {
			result = append(result, item)
		}
	}
	slices.SortFunc(result, compareImpact)
	return result, nil
}

func (t *tree) impactValue(c character, choices map[int]string, stat string, flags Conditions) func(int) float64 {
	return func(pos int) float64 {
		p := t.skill(c, pos)
		if choices[pos] == stat {
			return p.Stats["choice"]
		}
		n := Node{Position: pos, passive: p}
		value := p.Stats[stat]
		mods := n.effects(flags)
		effect, known := treeEffects[stat]
		for _, m := range mods {
			if (known && effect.Stat == m.Stat && effect.Kind == m.Kind) || (!known && bonusKey(m) == stat) {
				value += m.Value
			}
		}
		return value
	}
}

func compareImpact(a, b Impact) int {
	return cmp.Or(cmp.Compare(b.Total, a.Total), cmp.Compare(a.Distance, b.Distance), cmp.Compare(a.ID, b.ID))
}

// PowerRoute использует тот же обход и выбор пути, что и подсказка. Узлы
// маршрута перечислены от выбранной цели в сторону выделенной части дерева.
type PowerRoute struct {
	ID, Points int
	Name, Kind string
	Nodes      []int
}

func (flags Conditions) PowerRoutes(name string, asc int, nodes []int, blocked map[int]bool, limit int) ([]PowerRoute, error) {
	t, err := allocatedTree(name, asc, nodes)
	if err != nil {
		return nil, err
	}
	c, err := t.character(name, asc)
	if err != nil {
		return nil, err
	}
	c.flags = flags
	c.blocked = blocked
	paths := t.paths(c, t.origins(c, nodes))
	out := make([]PowerRoute, 0, len(paths))
	for id := range paths {
		if t.starts[id] {
			continue
		}
		route := t.powerRoute(c, id, paths)
		if limit > 0 && route.Points > limit {
			continue
		}
		if err := t.checkChoices(append(slices.Clone(nodes), route.Nodes...)); err == nil {
			out = append(out, route)
		}
	}
	return out, nil
}

func (t *tree) powerRoute(c character, id int, paths map[int]trail) PowerRoute {
	r := PowerRoute{ID: id, Name: t.skill(c, id).Name, Kind: t.Nodes[id].Kind}
	for n := id; paths[n].distance > 0; n = paths[n].parent {
		r.Nodes = append(r.Nodes, n)
		if !t.Nodes[n].Free {
			r.Points++
		}
	}
	return r
}

func cachedImpact(raw func(int) float64) func(int) float64 {
	cache := map[int]float64{}
	return func(id int) float64 {
		if v, ok := cache[id]; ok {
			return v
		}
		cache[id] = raw(id)
		return cache[id]
	}
}
