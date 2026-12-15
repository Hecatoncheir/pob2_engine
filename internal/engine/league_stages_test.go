package engine

import (
	"encoding/base64"
	"encoding/json"
	"maps"
	"strings"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/league"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

func TestLeagueStageChecksAndChanges(t *testing.T) {
	c, b := leagueTest(t)
	plan := `{"schema":1,"tree":"1.0.0","class":"Sorceress","steps":[{"level":2,"nodes":[54447]},{"level":20,"nodes":[54447]}]}`
	xml := b.XML + "\n<!-- PoB II progression: " + base64.StdEncoding.EncodeToString([]byte(plan)) + " -->"
	snap, err := c.LeagueSnapshot(t.Context(), []byte(xml))
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Baseline.Stages) != 2 || snap.Baseline.Stages[0].Stats["Life"] >= snap.Baseline.Stages[1].Stats["Life"] {
		t.Fatal(snap.Baseline.Stages)
	}
	data, _ := json.Marshal(snap)
	old, err := ReadLeagueSnapshot(data)
	if err != nil {
		t.Fatal(err)
	}
	report, err := c.CompareLeague(t.Context(), old, nil)
	if err != nil || len(report.Stages) != 2 || report.Preview == "" {
		t.Fatal(err, report.Conflicts)
	}
	for _, step := range report.Stages {
		if step.IssueDiff == nil || len(step.IssueDiff.Added)+len(step.IssueDiff.Removed) != 0 || step.Before == nil || !maps.Equal(step.Before.Stats, step.After.Stats) {
			t.Fatal(step)
		}
	}
	if report.IssueDiff == nil || len(report.IssueDiff.Added)+len(report.IssueDiff.Removed) != 0 {
		t.Fatal(report.IssueDiff)
	}
	old.Stages[0].Issues.Pending = append(old.Stages[0].Issues.Pending, build.Issue{Code: "unsupported", Message: "old"})
	diff, err := c.CompareLeague(t.Context(), old, nil)
	if err != nil || len(diff.Stages[0].IssueDiff.Removed) != 1 || len(diff.Stages[1].IssueDiff.Removed) != 0 {
		t.Fatal(diff.Stages, err)
	}
	old.Stages = nil
	old.Issues = nil
	legacy, err := c.CompareLeague(t.Context(), old, nil)
	if err != nil || len(legacy.Stages) != 2 || legacy.Stages[0].Before != nil || legacy.IssueDiff != nil {
		t.Fatal(err, legacy.Stages)
	}
}

func TestLeagueRuleDependency(t *testing.T) {
	pkg := rules.Active()
	base := league.Catalog{Version: LeagueVersion(), Rules: league.Entries{}}
	addRuleEntries(base.Rules, pkg)
	compare := func(replacement string) league.Diff {
		t.Helper()
		raw := strings.Replace(pkg.Raw(), "formula: value / 100", replacement, 1)
		other, err := rules.Load([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		dst := league.Catalog{Version: LeagueVersion(), Rules: league.Entries{}}
		addRuleEntries(dst.Rules, other)
		return league.Compare(base, dst)["rules"]
	}
	if diff := compare("formula: value / 100 # примечание"); diff.Changed != 0 {
		t.Fatal(diff)
	}
	diff := compare("formula: value / 100 + 0")
	if diff.Changed != 2 || diff.Entries[0].ID != "yaml.leech_percent" || diff.Entries[1].ID != "yaml.physical_leech" {
		t.Fatal(diff)
	}
}

func TestCompareIssues(t *testing.T) {
	a := build.Issue{Code: "unsupported", Path: "x", Message: "test"}
	b := a
	b.Path = "y"
	before := leagueIssues([]build.Issue{a, a, {Code: "estimate"}, {Code: "info"}})
	after := leagueIssues([]build.Issue{b, {Code: "calculated"}})
	d := compareIssues(before, after)
	if len(d.Added) != 1 || d.Added[0] != b || len(d.Removed) != 1 || d.Removed[0] != a || compareIssues(nil, after) != nil {
		t.Fatal(d)
	}
}
