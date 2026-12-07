package mcpapi

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestEngineSummaryKeepsOnlyVisibleResults(t *testing.T) {
	input := json.RawMessage(`{
		"revision": 7,
		"build": {
			"xml": "<PathOfBuilding2/>",
			"calculation": {"status": "complete", "stats": {"TotalDPS": 13, "FireResist": 20, "Unarmed": true}}
		}
	}`)
	got, revision := engineSummary(input)
	want := map[string]engineMetrics{
		"calculation": {Status: "complete", Stats: map[string]float64{"TotalDPS": 13}},
	}
	if revision != 7 || !reflect.DeepEqual(got, want) {
		t.Fatalf("ожидались только показатели расчёта на ревизии 7, получены %#v на ревизии %d", got, revision)
	}
}
