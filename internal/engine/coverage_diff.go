package engine

import (
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

type CoveragePair struct {
	From BuildCoverage `json:"from"`
	To   BuildCoverage `json:"to"`
}

type StatChange struct {
	Before *float64 `json:"before,omitempty"`
	After  *float64 `json:"after,omitempty"`
	Delta  *float64 `json:"delta,omitempty"`
}

type CoverageChanges struct {
	InputChanged   bool                  `json:"inputChanged"`
	VersionChanged bool                  `json:"versionChanged"`
	Added          []build.Issue         `json:"added"`
	Removed        []build.Issue         `json:"removed"`
	Stats          map[string]StatChange `json:"stats"`
}

// Сообщение может исчезнуть из-за смены экипировки или новой формулировки.
// Результат сравнения не трактует такие изменения как исправление расчёта.
func CompareCoverage(pair CoveragePair) (CoverageChanges, error) {
	a, b := pair.From, pair.To
	if !a.valid() || !b.valid() {
		return CoverageChanges{}, fmt.Errorf("нужны два полных отчёта coverage build схемы 1")
	}
	stats, err := statChanges(a.Stats, b.Stats)
	if err != nil {
		return CoverageChanges{}, err
	}
	return CoverageChanges{
		InputChanged: a.Input != b.Input, VersionChanged: a.Version != b.Version,
		Added: onlyIn(b.Issues, a.Issues), Removed: onlyIn(a.Issues, b.Issues), Stats: stats,
	}, nil
}

func (r BuildCoverage) valid() bool {
	if r.Schema != 1 || r.Input == "" || r.Version.Revision == "" || r.Version.Rules == "" || r.Stats == nil || r.Issues == nil || r.ByCode == nil || r.BySource == nil {
		return false
	}
	summary := summarizeCoverage(AuditReport{Issues: r.Issues})
	return len(summary.Issues) == len(r.Issues) && maps.Equal(summary.BySource, r.BySource) && maps.Equal(summary.ByCode, r.ByCode)
}

func onlyIn(current, previous []build.Issue) []build.Issue {
	seen := map[build.Issue]bool{}
	for _, issue := range previous {
		seen[issue] = true
	}
	result := []build.Issue{}
	for _, issue := range current {
		if !seen[issue] {
			result = append(result, issue)
		}
	}
	slices.SortFunc(result, compareIssue)
	return result
}

func statChanges(before, after map[string]float64) (map[string]StatChange, error) {
	result := map[string]StatChange{}
	for key, v := range before {
		n, ok := after[key]
		if !ok {
			result[key] = StatChange{Before: &v}
			continue
		}
		if n == v {
			continue
		}
		diff := n - v
		if math.IsInf(diff, 0) || math.IsNaN(diff) {
			return nil, fmt.Errorf("разница для %s выходит за допустимые пределы", key)
		}
		result[key] = StatChange{Before: &v, After: &n, Delta: &diff}
	}
	for key, v := range after {
		if _, ok := before[key]; !ok {
			result[key] = StatChange{After: &v}
		}
	}
	return result, nil
}
