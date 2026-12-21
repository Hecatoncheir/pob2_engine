package integration_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/league"
	"github.com/Hecatoncheir/pob2_engine/internal/engine"
)

func leagueFile(t *testing.T, dir, id string) {
	t.Helper()
	entry := league.Entry{Name: "Камень", Kind: "skill", Format: 2, Effects: id, Description: []string{"Урон " + id}}
	cat := league.Catalog{
		Version: league.Version{League: id, Tree: id, Client: id, Revision: id},
		Nodes:   league.Entries{"a": {Index: 1}}, Gems: league.Entries{"a": entry}, Items: league.Entries{"item": {Name: "База"}},
	}
	b := engine.Baseline{Catalog: cat, XML: "private-xml", Stats: map[string]float64{"Life": 999}}
	data, err := json.Marshal(engine.Snapshot{Schema: 1, Digest: league.Hash(b), Baseline: b})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, id+".json"), data, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestCompareTwoLeagueFiles(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("POB2_LEAGUE_DIR", dir)
	leagueFile(t, dir, "1")
	leagueFile(t, dir, "2")
	ctx := t.Context()
	output := cli(t, ctx, 0, "league", "compare", "--from", "@1.json", "--to", "@2.json", "--category", "gems", "--kind", "changed", "--query", "урон", "--limit", "1")
	var expected map[string]any
	if err := json.Unmarshal(output, &expected); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(output, []byte("private-xml")) || bytes.Contains(output, []byte("Life")) || !bytes.Contains(output, []byte("Урон 2")) {
		t.Fatal(string(output))
	}
	for _, args := range [][]string{{"mcp", "--standalone", "--session", "test"}, {"workbench"}, {"pob2mcp", "--endpoint", filepath.Join(dir, "closed")}} {
		t.Run(args[0], func(t *testing.T) {
			session := openMCP(t, ctx, args...)
			inputs := map[string]any{"from": "1.json", "to": "2.json", "category": "gems", "kind": "changed", "query": "урон", "limit": 1}
			result := call(t, ctx, session, "pob_league_compare", inputs, false)
			if !reflect.DeepEqual(expected, result.StructuredContent) {
				t.Fatalf("CLI %s, MCP %+v", output, result.StructuredContent)
			}
			call(t, ctx, session, "pob_league_version", map[string]any{}, false)
			call(t, ctx, session, "pob_league_list", map[string]any{}, false)
			call(t, ctx, session, "pob_league_compare", map[string]any{"from": "../file.json"}, true)
			call(t, ctx, session, "pob_league_snapshot", map[string]any{"name": "../file.json"}, true)
		})
	}
}

func TestLeagueTreeSummary(t *testing.T) {
	ctx := t.Context()
	raw := cli(t, ctx, 0, "league", "compare", "--from", "0.5.5", "--category", "nodes", "--summary")
	var report engine.LeagueReport
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	nodes := report.Changes["nodes"]
	if len(nodes.Entries) != 0 || nodes.Added != 555 || nodes.Removed != 111 || nodes.Changed != 1252 {
		t.Fatal(string(raw))
	}
}
