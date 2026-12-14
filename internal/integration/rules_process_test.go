package integration_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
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

func TestInstalledRuleIsApplied(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	t.Setenv("POB2_RULES_DIR", root)
	raw := cli(t, ctx, 0, "rules", "export")
	edited := bytes.Replace(raw, []byte("formula: value / 100"), []byte("formula: value / 100 + (value == 1200)"), 1)
	path := filepath.Join(root, "change.yaml")
	if err := os.WriteFile(path, edited, 0600); err != nil {
		t.Fatal(err)
	}
	sum := fmt.Sprintf("%x", sha256.Sum256(edited))
	cli(t, ctx, 0, "rules", "install", "--file", path, "--sha256", sum)
	check := func(expected float64) {
		t.Helper()
		s := openMCP(t, ctx, "workbench")
		req := map[string]any{"id": "leech_percent", "values": map[string]any{"value": 1200}}
		got := call(t, ctx, s, "pob_rules_explain", req, false)
		values := got.StructuredContent.(map[string]any)["values"].(map[string]any)
		if values["leech_percent"] != expected {
			t.Fatal(values)
		}
	}
	check(13)
	cli(t, ctx, 0, "rules", "rollback")
	check(12)
}
