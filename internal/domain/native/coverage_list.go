package native

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// В строках возвращаем всё описание узла. В дереве одна запись о выборе
// может охватывать несколько строк, поэтому не приписываем пропуск одной из них.
type CoverageQuery struct {
	Group  string `json:"group,omitempty" jsonschema:"Группа дерева main или ascendancies или classes или branches"`
	Kind   string `json:"kind,omitempty" jsonschema:"Режим missing или partial или unknown или recognized или conditional или pending или bonus или scenario или all"`
	Mode   string `json:"mode,omitempty" jsonschema:"Обычный расчёт (default) или traps или daggers"`
	Query  string `json:"query,omitempty" jsonschema:"Номер либо название либо вариант либо текст свойства GGG"`
	Offset int    `json:"offset,omitempty" jsonschema:"Число пропускаемых записей"`
	Limit  int    `json:"limit,omitempty" jsonschema:"Размер страницы от 1 до 100"`
}
type CoverageEntry struct {
	ClientEffects []ClientEffect `json:"clientEffects,omitempty"`
	Group         string         `json:"group"`
	Position      int            `json:"position"`
	Variant       string         `json:"variant,omitempty"`
	Name          string         `json:"name"`
	Kind          string         `json:"kind"`
	Unparsed      int            `json:"unparsed"`
	Lines         []string       `json:"lines"`
	Missing       []string       `json:"missing,omitempty"`
}
type CoveragePage struct {
	Tree    string          `json:"tree"`
	Total   int             `json:"total"`
	Offset  int             `json:"offset"`
	Entries []CoverageEntry `json:"entries"`
}

func coverageNode(pos int, p passive, flags Conditions) Node {
	n := Node{passive: p, Position: pos}
	n.effects(flags)
	n.readGrants()
	return n
}
func (q *CoverageQuery) prepare() error {
	if q.Limit == 0 {
		q.Limit = 25
	}
	if q.Offset < 0 || q.Limit < 1 || q.Limit > 100 {
		return fmt.Errorf("нужны неотрицательное смещение и размер страницы 1–100")
	}
	if !slices.Contains([]string{"", "main", "ascendancies", "classes", "branches"}, q.Group) {
		return fmt.Errorf("неизвестная группа дерева %q", q.Group)
	}
	if !slices.Contains([]string{"", "missing", "partial", "unknown", "recognized", "all", "conditional", "pending", "bonus", "scenario"}, q.Kind) {
		return fmt.Errorf("неизвестный вид разбора %q", q.Kind)
	}
	if !slices.Contains([]string{"", "default", "traps", "daggers"}, q.Mode) {
		return fmt.Errorf("неизвестный режим %q", q.Mode)
	}
	q.Query = strings.ToLower(strings.TrimSpace(q.Query))
	return nil
}
func (q CoverageQuery) matches(group string, pos int, variant string, p passive) bool {
	if len(p.Lines) == 0 || q.Group != "" && group != q.Group {
		return false
	}
	if q.Query == "" || q.Query == strconv.Itoa(pos) {
		return true
	}
	return strings.Contains(strings.ToLower(p.Name+"\n"+variant+"\n"+strings.Join(p.Lines, "\n")), q.Query)
}
func (n Node) coverageKind() string {
	if n.Unknown == 0 {
		return "recognized"
	}
	if n.Unknown < len(n.Lines) {
		return "partial"
	}
	return "unknown"
}
func (q CoverageQuery) includes(n Node) bool {
	switch q.Kind {
	case "", "missing":
		return n.Unknown > 0
	case "scenario":
		return n.scenarioCount() > 0
	case "bonus":
		return n.bonusCount() > 0
	case "pending":
		return n.pendingCount() > 0
	case "conditional":
		return len(n.Missing) > 0
	case "all":
		return true
	default:
		return q.Kind == n.coverageKind()
	}
}
func ListCoverage(q CoverageQuery) (CoveragePage, error) {
	page := CoveragePage{Offset: q.Offset, Entries: []CoverageEntry{}}
	if err := q.prepare(); err != nil {
		return page, err
	}
	t, err := oracleTree()
	if err != nil {
		return page, err
	}
	page.Tree = t.Version
	flags := Conditions{}
	if q.Mode == "traps" {
		flags["linkedHazard"] = true
	}
	if q.Mode == "daggers" {
		flags["dagger"] = true
	}
	t.visitPassives(func(group string, pos int, variant string, p passive) {
		if !q.matches(group, pos, variant, p) {
			return
		}
		n := coverageNode(pos, p, flags)
		if !q.includes(n) {
			return
		}
		page.Total++
		if page.Total <= q.Offset || len(page.Entries) >= q.Limit {
			return
		}
		page.Entries = append(page.Entries, CoverageEntry{Group: group, Position: pos, Variant: variant, Name: n.Name, Kind: n.coverageKind(), Unparsed: n.Unknown, Lines: slices.Clone(n.Lines), Missing: n.Missing, ClientEffects: n.ClientEffects})
	})
	return page, nil
}
