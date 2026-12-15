package native

import (
	"reflect"
	"testing"
)

func TestCoveragePagesMatchSummary(t *testing.T) {
	for mode, flags := range map[string]Conditions{"default": {}, "traps": {"linkedHazard": true}, "daggers": {"dagger": true}} {
		summary, err := ScanTree(flags)
		if err != nil {
			t.Fatal(err)
		}
		q := CoverageQuery{Group: "main", Mode: mode, Limit: 2}
		page, err := ListCoverage(q)
		if err != nil || page.Total != summary.Main.Partial+summary.Main.Unknown || len(page.Entries) != 2 {
			t.Fatal(mode, page, err)
		}
		q.Limit, q.Offset = 1, 1
		second, err := ListCoverage(q)
		if err != nil || len(second.Entries) != 1 || !reflect.DeepEqual(second.Entries[0], page.Entries[1]) {
			t.Fatal(second, err)
		}
		q.Offset = page.Total
		last, err := ListCoverage(q)
		if err != nil || last.Total != page.Total || last.Entries == nil || len(last.Entries) != 0 {
			t.Fatal(last, err)
		}
	}
}

func TestCoverageQuery(t *testing.T) {
	for _, q := range []CoverageQuery{{Query: "57008"}, {Query: "dEfLeCt hItS yOu TaKe"}} {
		q.Kind, q.Group = "conditional", "ascendancies"
		page, err := ListCoverage(q)
		if err != nil || page.Total != 1 || page.Entries[0].Position != 57008 || page.Entries[0].Variant != "Duelist1" || page.Entries[0].Missing[0] != "defensiveStyle" {
			t.Fatal(page, err)
		}
	}
	for _, q := range []CoverageQuery{{Limit: 101}, {Limit: -1}, {Offset: -1}, {Group: "bad"}, {Mode: "bad"}, {Kind: "bad"}} {
		if _, err := ListCoverage(q); err == nil {
			t.Fatal(q)
		}
	}
}
