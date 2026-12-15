package native

import (
	"fmt"
	"maps"
	"slices"
)

// У двух вариантов Лича общие игровые позиции. Старший бит нужен
// только для показа второго экземпляра, в расчёт он не передаётся.
const alternateView = 1 << 16

func (t *tree) visibleBranches(c character, key string) []branch {
	list := t.variants[key]
	if len(list) == 2 && c.selected.Portrait == list[1].Portrait {
		return []branch{list[1], list[0]}
	}
	return list
}

func (t *tree) inBranch(c character, b branch, id int, alternate bool) Position {
	selected := c.selected.Portrait == b.Portrait
	c.selected = b
	p := t.position(c, id)
	p.X = b.X + (p.X-b.CX)*b.Scale
	p.Y = b.Y + (p.Y-b.CY)*b.Scale
	p.Portrait = b.Portrait
	p.BranchName = b.Name
	p.Preview = !selected
	if alternate {
		p.SourceID = p.ID
		p.ID += alternateView
		for i := range p.Edges {
			p.Edges[i] += alternateView
		}
	}
	return p
}

// Overview включает все восхождения независимо от текущего выбора.
func Overview(name string, asc int) ([]Position, error) {
	t, err := characterTree(name, asc)
	if err != nil {
		return nil, err
	}
	c, err := t.character(name, asc)
	if err != nil {
		return nil, err
	}
	out := make([]Position, 0, len(t.Nodes))
	for _, id := range slices.Sorted(maps.Keys(t.Nodes)) {
		key := t.Nodes[id].Branch
		if key == "" {
			out = append(out, t.position(c, id))
			continue
		}
		for i, b := range t.visibleBranches(c, key) {
			out = append(out, t.inBranch(c, b, id, i > 0))
		}
	}
	return out, nil
}

// Inspect разрешает просмотр. Изменения по-прежнему проходят через Lookup.
func Inspect(name string, asc, id int) (Position, error) {
	t, err := characterTree(name, asc)
	if err != nil {
		return Position{}, err
	}
	c, err := t.character(name, asc)
	if err != nil {
		return Position{}, err
	}
	original := id % alternateView
	v, ok := t.Nodes[original]
	if ok && v.Branch == "" && id == original {
		return t.position(c, id), nil
	}
	list := t.visibleBranches(c, v.Branch)
	i := id / alternateView
	if !ok || i < 0 || i >= len(list) {
		return Position{}, fmt.Errorf("нет узла %d", id)
	}
	return t.inBranch(c, list[i], original, i > 0), nil
}

// Для чужой ветви показываем отдельный путь от её старта без изменения сборки.
func HoverRoute(name string, asc int, nodes []int, p Position, blocked map[int]bool) (Route, error) {
	return HoverRouteFrom(name, asc, nodes, p, blocked, 0)
}

// Дополнительная точка отсчёта разрешена только доступным узлом Следопыта.
func HoverRouteFrom(name string, asc int, nodes []int, p Position, blocked map[int]bool, extra int) (Route, error) {
	t, err := allocatedTree(name, asc, nodes)
	if err != nil {
		return Route{}, err
	}
	c, err := t.character(name, asc)
	if err != nil {
		return Route{}, err
	}
	if !p.Preview {
		c.blocked = blocked
		if extra != 0 && c.selected.ID == "Ranger3" && slices.Contains(nodes, 16433) && (extra == t.Classes["Warrior"].Start || extra == t.Classes["Sorceress"].Start) {
			c.extraStart = extra
		}
		return t.route(c, nodes, p.ID)
	}
	offset := p.ID - p.ID%alternateView
	c.selected = t.visibleBranches(c, p.Branch)[offset/alternateView]
	r, err := t.route(c, nil, p.ID-offset)
	r.Origin += offset
	for i := range r.Nodes {
		r.Nodes[i] += offset
	}
	return r, err
}
