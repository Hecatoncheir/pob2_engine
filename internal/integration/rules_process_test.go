package integration_test

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"
)

func TestRuleAdapters(t *testing.T) {
	ctx := t.Context()
	raw := cli(t, ctx, 0, "rules", "explain", "physical_leech", "--values", `{"value":1600,"physical":1000}`)
	var want map[string]any
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"mcp", "--standalone", "--session", "test"}, {"workbench"}, {"pob2mcp", "--endpoint", filepath.Join(t.TempDir(), "closed")}} {
		t.Run(args[0], func(t *testing.T) {
			s := openMCP(t, ctx, args...)
			req := map[string]any{"id": "physical_leech", "values": map[string]any{"value": 1600, "physical": 1000}}
			got := call(t, ctx, s, "pob_rules_explain", req, false)
			if !reflect.DeepEqual(want, got.StructuredContent) {
				t.Fatalf("CLI %s, MCP %+v", raw, got.StructuredContent)
			}
			call(t, ctx, s, "pob_rules_test", map[string]any{"yaml": "bad: 1"}, true)
		})
	}
}
