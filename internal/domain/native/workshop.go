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
	ID                           int
	X, Y                         float64
	Name, Kind, Icon             string
	Choice                       bool
	Lines                        []string
	Edges                        []int
	Branch, Portrait, Background string
	Preview                      bool
	SourceID                     int
	Locked, Free                 bool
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
	return out, nil
}

func Path(name string, asc int, nodes []int, target int) ([]int, error) {
	t, err := official()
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
	t, err := official()
	if err != nil {
		return nil, err
	}
	c, err := t.character(name, asc)
	if err != nil {
		return nil, err
	}
	r := &Result{Tree: t.Version, Stats: map[string]float64{}, Class: name, Start: c.Start}
	ids := t.validNodes(c, nodes, r)
	if err := t.checkChoices(ids); err != nil {
		return nil, err
	}
	if err := t.apply(c, ids, choices, r); err != nil {
		return nil, err
	}
	r.totals(extra)
	return r, nil
}

func (t *tree) validNodes(c character, nodes []int, r *Result) []int {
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

func Impacts(name string, asc int, nodes []int, choices map[int]string, stat string, limit int) ([]Impact, error) {
	t, err := official()
	if err != nil {
		return nil, err
	}
	c, err := t.character(name, asc)
	if err != nil {
		return nil, err
	}
	paths := t.paths(c, t.origins(c, nodes))
	return t.impacts(c, paths, choices, stat, limit), nil
}

func (t *tree) impacts(c character, paths map[int]trail, choices map[int]string, stat string, limit int) []Impact {
	value := t.impactValue(c, choices, stat)
	result := []Impact{}
	for id, step := range paths {
		if t.starts[id] || limit > 0 && step.distance > limit {
			continue
		}
		own := value(id)
		if own == 0 {
			continue
		}
		item := Impact{ID: id, Distance: step.distance, Name: t.skill(c, id).Name, Kind: t.Nodes[id].Kind, Taken: step.distance == 0, Value: own, Total: own}
		for n := step.parent; paths[n].distance > 0; n = paths[n].parent {
			item.Total += value(n)
		}
		result = append(result, item)
	}
	slices.SortFunc(result, compareImpact)
	return result
}

func (t *tree) impactValue(c character, choices map[int]string, stat string) func(int) float64 {
	return func(pos int) float64 {
		p := t.skill(c, pos)
		if choices[pos] == stat {
			return p.Stats["choice"]
		}
		return p.Stats[stat]
	}
}

func compareImpact(a, b Impact) int {
	return cmp.Or(cmp.Compare(b.Total, a.Total), cmp.Compare(a.Distance, b.Distance), cmp.Compare(a.ID, b.ID))
}
