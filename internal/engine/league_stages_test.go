package engine

import (
	"encoding/base64"
	"encoding/json"
	"maps"
	"strings"
	"testing"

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
		if step.Before == nil || !maps.Equal(step.Before.Stats, step.After.Stats) {
			t.Fatal(step)
		}
	}
	old.Stages = nil
	legacy, err := c.CompareLeague(t.Context(), old, nil)
	if err != nil || len(legacy.Stages) != 2 || legacy.Stages[0].Before != nil {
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
