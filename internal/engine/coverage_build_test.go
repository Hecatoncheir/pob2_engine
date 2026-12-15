package engine

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestCoverageSources(t *testing.T) {
	a := build.Issue{Code: "unsupported", Path: "tree.123", Message: "Свойство"}
	b := a
	b.Path = "tree.456"
	c := build.Issue{Code: "missing", Path: "config.enemy", Message: "Противник"}
	report := summarizeCoverage(AuditReport{Issues: []build.Issue{b, c, a, b}, Stats: map[string]float64{"Life": 0}})
	if len(report.Issues) != 3 || report.BySource["tree"] != 2 || report.ByCode["missing"] != 1 || report.Issues[1] != a {
		t.Fatal(report)
	}
	if _, ok := report.Stats["Life"]; !ok || len(report.Stats) != 1 {
		t.Fatal(report.Stats)
	}
}

func TestCompareCoverage(t *testing.T) {
	a := summarizeCoverage(AuditReport{Input: "first", Stats: map[string]float64{"Life": 45, "HitDPS": 0}, Issues: []build.Issue{{Code: "missing", Path: "tree.1", Message: "Условие"}}})
	b := summarizeCoverage(AuditReport{Input: "second", Stats: map[string]float64{"Life": 46, "Mana": 0}, Issues: []build.Issue{{Code: "missing", Path: "tree.2", Message: "Условие"}}})
	pair := CoveragePair{From: a, To: a}
	same, err := CompareCoverage(pair)
	if err != nil || len(same.Stats)+len(same.Added)+len(same.Removed) != 0 || same.InputChanged || same.VersionChanged {
		t.Fatal(same, err)
	}
	b.Version.Rules = "other"
	diff, err := CompareCoverage(CoveragePair{From: a, To: b})
	if err != nil || !diff.InputChanged || !diff.VersionChanged || len(diff.Added) != 1 || len(diff.Removed) != 1 || diff.Removed[0].Path != "tree.1" {
		t.Fatal(diff, err)
	}
	if len(diff.Stats) != 3 || *diff.Stats["Life"].Delta != 1 || diff.Stats["Mana"].Before != nil || *diff.Stats["Mana"].After != 0 || diff.Stats["HitDPS"].Delta != nil || *diff.Stats["HitDPS"].Before != 0 {
		t.Fatal(diff.Stats)
	}
	pair.From.Schema = 2
	if _, err := CompareCoverage(pair); err == nil {
		t.Fatal("Неизвестная схема принята")
	}
	pair.From = a
	pair.From.ByCode["missing"] = 5
	if _, err := CompareCoverage(pair); err == nil {
		t.Fatal("Приняты неверные счётчики")
	}
}

func TestWorkshopCoverageMatchesBuild(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/native/sessions/unparsed-custom-modifier.xml")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := build.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	report, err := c.ReadBuildReport(t.Context(), doc, "Сборка")
	if err != nil {
		t.Fatal(err)
	}
	var result struct{ CoverageReport BuildCoverage }
	if err = json.Unmarshal(report, &result); err != nil {
		t.Fatal(err)
	}
	expected, err := CheckCoverage(t.Context(), CoverageBuildInput{XML: string(raw)})
	if err != nil || !result.CoverageReport.valid() || !reflect.DeepEqual(expected, result.CoverageReport) {
		t.Fatal(err, result.CoverageReport)
	}
}
