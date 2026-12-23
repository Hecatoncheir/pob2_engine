package native

import (
	"fmt"
	"slices"
)

type branch struct {
	ID, Name, Intro, Portrait string
	CX, CY, X, Y, Scale       float64
	Start                     int
	Overrides                 map[int]passive
}

// Индексы соответствуют GGG. У некоторых классов между ветвями есть пустые места.
func (t *tree) character(name string, asc int) (character, error) {
	c, ok := t.Classes[name]
	if !ok {
		return c, fmt.Errorf("неизвестный класс %q", name)
	}
	if asc == 0 {
		return c, nil
	}
	if asc < 1 || asc > len(c.Branches) || c.Branches[asc-1].Start == 0 {
		return c, fmt.Errorf("у класса %s нет восхождения %d", name, asc)
	}
	c.selected = c.Branches[asc-1]
	return c, nil
}

func (c character) available(v vertex) bool {
	return (v.Branch == "" || v.Branch == c.selected.ID) && c.unlocked(v)
}

func (c character) roots() []int {
	if c.selected.Start == 0 {
		return []int{c.Start}
	}
	if c.extraStart != 0 {
		return []int{c.Start, c.selected.Start, c.extraStart}
	}
	return []int{c.Start, c.selected.Start}
}

func (t *tree) origins(c character, nodes []int) []int {
	c.allocated = nodes
	origins := c.roots()
	for _, id := range nodes {
		v, ok := t.Nodes[id]
		if ok && !v.Locked && c.available(v) && !t.starts[id] && !c.blocked[id] {
			origins = append(origins, id)
		}
	}
	return origins
}

func (t *tree) checkChoices(ids []int) error {
	chosen := map[int]int{}
	warband := ""
	for _, id := range ids {
		if gem := warbandGem(t.Nodes[id]); gem != "" {
			if warband != "" && gem != warband {
				return fmt.Errorf("нельзя сочетать пассивные умения разных отрядов")
			}
			warband = gem
		}
		parent := t.Nodes[id].Parent
		if parent == 0 {
			continue
		}
		if old := chosen[parent]; old != 0 && old != id {
			return fmt.Errorf("сначала снимите выбор варианта %d", old)
		}
		chosen[parent] = id
	}
	return nil
}

func (t *tree) position(c character, id int) Position {
	v := t.Nodes[id]
	p := t.skill(c, id)
	if id == c.selected.Start && id != 0 {
		p.Name = c.selected.Name
		p.Lines = []string{c.selected.Intro}
	}
	if id == 16433 && len(p.Lines) == 0 {
		for _, child := range v.Edges {
			if t.Nodes[child].Parent == id {
				p.Lines = append(p.Lines, t.skill(c, child).Name)
			}
		}
	}
	parentName := ""
	if v.Parent != 0 {
		parentName = t.skill(c, v.Parent).Name
	}
	return Position{ID: id, ParentName: parentName, X: v.X, Y: v.Y, Name: p.Name, Kind: v.Kind, Icon: p.Icon, Background: v.Background, Choice: p.Stats["choice"] > 0,
		Lines: slices.Clone(p.Lines), Edges: slices.Clone(v.Edges), Requires: slices.Clone(v.Requires), Branch: v.Branch, QuestFlag: v.QuestFlag, Locked: v.Locked, Free: v.Free}
}

func Lookup(name string, asc, id int) (Position, error) {
	t, err := characterTree(name, asc)
	if err != nil {
		return Position{}, err
	}
	c, err := t.character(name, asc)
	if err != nil {
		return Position{}, err
	}
	v, ok := t.Nodes[id]
	// Поиск по ID нужен и для возврата очков ранее сохранённой ветви.
	if !ok || (v.Branch != "" && v.Branch != c.selected.ID) {
		return Position{}, fmt.Errorf("узел %d недоступен этому персонажу", id)
	}
	return t.position(c, id), nil
}

func Requirements(id int) []int {
	tree, err := official()
	if err != nil {
		return nil
	}
	return slices.Clone(tree.Nodes[id].Requires)
}
