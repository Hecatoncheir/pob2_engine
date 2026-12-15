package engine

import (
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
