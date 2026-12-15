package engine

import (
	"cmp"
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"slices"
)

// У старых снимков нет перечня ограничений. Пустой проверенный список
// отличается от отсутствия проверки.
type LeagueIssues struct {
	Pending []build.Issue `json:"pending"`
}

type LeagueIssueDiff struct {
	Added   []build.Issue `json:"added"`
	Removed []build.Issue `json:"removed"`
}

func leagueIssues(all []build.Issue) *LeagueIssues {
	items := []build.Issue{}
	for _, v := range all {
		if pending(v) {
			items = append(items, v)
		}
	}
	slices.SortFunc(items, func(a, b build.Issue) int {
		return cmp.Or(cmp.Compare(a.Code, b.Code), cmp.Compare(a.Path, b.Path), cmp.Compare(a.Message, b.Message))
	})
	return &LeagueIssues{Pending: slices.Compact(items)}
}

func onlyIssues(a, b []build.Issue) []build.Issue {
	known := make(map[build.Issue]bool, len(b))
	for _, v := range b {
		known[v] = true
	}
	result := []build.Issue{}
	for _, v := range a {
		if !known[v] {
			result = append(result, v)
		}
	}
	return result
}

func compareIssues(before, after *LeagueIssues) *LeagueIssueDiff {
	if before == nil || after == nil {
		return nil
	}
	return &LeagueIssueDiff{Added: onlyIssues(after.Pending, before.Pending), Removed: onlyIssues(before.Pending, after.Pending)}
}
