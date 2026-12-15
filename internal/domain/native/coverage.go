package native

import (
	"maps"
	"slices"
)

type PassiveExample struct {
	Position int    `json:"position"`
	Name     string `json:"name"`
	Variant  string `json:"variant,omitempty"`
	Unparsed int    `json:"unparsed"`
}

// Считаем только позиции с описанием. Разбор строки не подтверждает
// применимость её эффекта к выбранной сборке или совпадение с игрой.
type PassiveCoverage struct {
	Examples      []PassiveExample `json:"examples,omitempty"`
	Total         int              `json:"total"`
	Recognized    int              `json:"recognized"`
	Partial       int              `json:"partial"`
	Unknown       int              `json:"unknown"`
	UnparsedLines int              `json:"unparsedLines"`
	Conditional   int              `json:"conditional"`
}

type TreeCoverage struct {
	Main         PassiveCoverage `json:"main"`
	Ascendancies PassiveCoverage `json:"ascendancies"`
	Classes      PassiveCoverage `json:"classes"`
	Branches     PassiveCoverage `json:"branches"`
}

func (c *PassiveCoverage) record(pos int, variant string, p passive, flags Conditions) {
	if len(p.Lines) == 0 {
		return
	}
	n := Node{passive: p, Position: pos}
	n.effects(flags)
	n.readGrants()
	if n.Unknown > 0 && len(c.Examples) < 10 {
		c.Examples = append(c.Examples, PassiveExample{pos, p.Name, variant, n.Unknown})
	}
	c.Total++
	c.UnparsedLines += n.Unknown
	if len(n.Missing) > 0 {
		c.Conditional++
	}
	switch {
	case n.Unknown == 0:
		c.Recognized++
	case n.Unknown < len(p.Lines):
		c.Partial++
	default:
		c.Unknown++
	}
}

func (c *PassiveCoverage) replacements(variant string, rows map[int]passive, flags Conditions) {
	for _, pos := range slices.Sorted(maps.Keys(rows)) {
		c.record(pos, variant, rows[pos], flags)
	}
}

func ScanTree(flags Conditions) (TreeCoverage, error) {
	var report TreeCoverage
	t, err := official()
	if err != nil {
		return report, err
	}
	for _, pos := range slices.Sorted(maps.Keys(t.Nodes)) {
		v := t.Nodes[pos]
		group := &report.Main
		if v.Branch != "" {
			group = &report.Ascendancies
		}
		group.record(pos, v.Branch, v.passive, flags)
	}
	for _, name := range slices.Sorted(maps.Keys(t.Classes)) {
		cl := t.Classes[name]
		report.Classes.replacements(name, cl.Overrides, flags)
		for _, branch := range cl.Branches {
			report.Branches.replacements(branch.ID, branch.Overrides, flags)
		}
	}
	return report, nil
}
