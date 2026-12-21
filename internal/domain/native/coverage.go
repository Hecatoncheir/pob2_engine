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
	Scenario      int              `json:"scenario"`
	ScenarioLines int              `json:"scenarioLines"`
	BonusOnly     int              `json:"bonusOnly"`
	BonusLines    int              `json:"bonusLines"`
	Pending       int              `json:"pending"`
	PendingLines  int              `json:"pendingLines"`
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
	n := coverageNode(pos, p, flags)
	if n.Unknown > 0 && len(c.Examples) < 10 {
		c.Examples = append(c.Examples, PassiveExample{pos, p.Name, variant, n.Unknown})
	}
	c.Total++
	if count := n.scenarioCount(); count > 0 {
		c.Scenario++
		c.ScenarioLines += count
	}
	if count := n.bonusCount(); count > 0 {
		c.BonusOnly++
		c.BonusLines += count
	}
	if count := n.pendingCount(); count > 0 {
		c.Pending++
		c.PendingLines += count
	}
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

type coverageVisit func(group string, pos int, variant string, p passive)

func visitVariants(group, variant string, rows map[int]passive, visit coverageVisit) {
	for _, pos := range slices.Sorted(maps.Keys(rows)) {
		visit(group, pos, variant, rows[pos])
	}
}

func (t *tree) visitPassives(visit coverageVisit) {
	for _, pos := range slices.Sorted(maps.Keys(t.Nodes)) {
		v := t.Nodes[pos]
		group := "main"
		if v.Branch != "" {
			group = "ascendancies"
		}
		visit(group, pos, v.Branch, v.passive)
	}
	for _, name := range slices.Sorted(maps.Keys(t.Classes)) {
		cl := t.Classes[name]
		visitVariants("classes", name, cl.Overrides, visit)
		for _, branch := range cl.Branches {
			visitVariants("branches", branch.ID, branch.Overrides, visit)
		}
	}
}

func ScanTree(flags Conditions) (TreeCoverage, error) {
	var report TreeCoverage
	t, err := oracleTree()
	if err != nil {
		return report, err
	}
	groups := map[string]*PassiveCoverage{"main": &report.Main, "ascendancies": &report.Ascendancies, "classes": &report.Classes, "branches": &report.Branches}
	t.visitPassives(func(group string, pos int, variant string, p passive) {
		groups[group].record(pos, variant, p, flags)
	})
	return report, nil
}
