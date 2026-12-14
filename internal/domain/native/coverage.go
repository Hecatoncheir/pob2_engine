package native

// Считаем только позиции с описанием. Разбор строки не подтверждает
// применимость её эффекта к выбранной сборке или совпадение с игрой.
type PassiveCoverage struct {
	Total         int `json:"total"`
	Recognized    int `json:"recognized"`
	Partial       int `json:"partial"`
	Unknown       int `json:"unknown"`
	UnparsedLines int `json:"unparsedLines"`
	Conditional   int `json:"conditional"`
}

type TreeCoverage struct {
	Main         PassiveCoverage `json:"main"`
	Ascendancies PassiveCoverage `json:"ascendancies"`
	Classes      PassiveCoverage `json:"classes"`
	Branches     PassiveCoverage `json:"branches"`
}

func (c *PassiveCoverage) record(p passive, flags Conditions) {
	if len(p.Lines) == 0 {
		return
	}
	n := Node{passive: p}
	n.effects(flags)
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

func (c *PassiveCoverage) replacements(rows map[int]passive, flags Conditions) {
	for _, p := range rows {
		c.record(p, flags)
	}
}

func ScanTree(flags Conditions) (TreeCoverage, error) {
	var report TreeCoverage
	t, err := official()
	if err != nil {
		return report, err
	}
	for _, v := range t.Nodes {
		group := &report.Main
		if v.Branch != "" {
			group = &report.Ascendancies
		}
		group.record(v.passive, flags)
	}
	for _, cl := range t.Classes {
		report.Classes.replacements(cl.Overrides, flags)
		for _, branch := range cl.Branches {
			report.Branches.replacements(branch.Overrides, flags)
		}
	}
	return report, nil
}
