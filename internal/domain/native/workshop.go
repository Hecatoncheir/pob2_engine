package native

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
)

const SourceSHA256 = "765bcfa6f95d7361d8f0dbd820a38b32fe0a02ecf616bfbac75eba4b8e0f5966"

type Class struct {
	ID, Start int
	Name      string
	Attributes
	Ascensions []string
}
type Position struct {
	ID               int
	X, Y             float64
	Name, Kind, Icon string
	Choice           bool
	Lines            []string
	Edges            []int
}

func Classes() ([]Class, error) {
	t, err := official()
	if err != nil {
		return nil, err
	}
	var out []Class
	for name, c := range t.Classes {
		out = append(out, Class{c.ID, c.Start, name, c.Attributes, slices.Clone(c.Ascensions)})
	}
	slices.SortFunc(out, func(a, b Class) int { return a.ID - b.ID })
	return out, nil
}

func Positions(name string) ([]Position, error) {
	t, err := official()
	if err != nil {
		return nil, err
	}
	c, ok := t.Classes[name]
	if !ok {
		return nil, fmt.Errorf("неизвестный класс %q", name)
	}
	out := make([]Position, 0, len(t.Nodes))
	for _, id := range slices.Sorted(maps.Keys(t.Nodes)) {
		v := t.Nodes[id]
		p := t.skill(c, id)
		out = append(out, Position{id, v.X, v.Y, p.Name, v.Kind, p.Icon, p.Stats["choice"] > 0, slices.Clone(p.Lines), slices.Clone(v.Edges)})
	}
	return out, nil
}

func Path(name string, nodes []int, target int) ([]int, error) {
	t, err := official()
	if err != nil {
		return nil, err
	}
	c, ok := t.Classes[name]
	if !ok {
		return nil, fmt.Errorf("неизвестный класс %q", name)
	}
	paths := t.paths(c, append([]int{c.Start}, nodes...))
	if _, ok := paths[target]; !ok {
		return nil, fmt.Errorf("нет пути к узлу %d", target)
	}
	path := []int{}
	for n := target; paths[n].distance > 0; n = paths[n].parent {
		path = append(path, n)
	}
	slices.Reverse(path)
	return path, nil
}

// Для открытой сборки учитываем ровно выделенные узлы, включая выбор атрибутов.
func Allocated(name string, nodes []int, choices map[int]string, base Base) (*Result, error) {
	t, err := official()
	if err != nil {
		return nil, err
	}
	c, ok := t.Classes[name]
	if !ok {
		return nil, fmt.Errorf("неизвестный класс %q", name)
	}
	r := &Result{Tree: t.Version, Stats: map[string]float64{}, Class: name, Start: c.Start}
	ids := []int{c.Start}
	for _, n := range nodes {
		if n == c.Start {
			continue
		}
		if _, ok := t.Nodes[n]; !ok || t.starts[n] {
			r.Issues = append(r.Issues, fmt.Sprintf("Узел %d вне основного дерева", n))
			continue
		}
		ids = append(ids, n)
	}
	if err := t.apply(c, ids, choices, r); err != nil {
		return nil, err
	}
	r.Points = len(ids) - 1
	r.Totals = totals(c.Attributes, base, r.Stats)
	return r, nil
}

// Impact показывает вклад свойства самого узла и всего кратчайшего пути.
// Это сумма модификаторов из дерева, до применения к экипировке.
type Impact struct {
	ID, Distance int
	Name, Kind   string
	Taken        bool
	Value, Total float64
}

func Impacts(name string, nodes []int, choices map[int]string, stat string, limit int) ([]Impact, error) {
	t, err := official()
	if err != nil {
		return nil, err
	}
	c, ok := t.Classes[name]
	if !ok {
		return nil, fmt.Errorf("неизвестный класс %q", name)
	}
	paths := t.paths(c, append([]int{c.Start}, nodes...))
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
