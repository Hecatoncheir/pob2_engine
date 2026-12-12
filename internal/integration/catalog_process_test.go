package integration_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/application"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func decodeCatalogJSON[T any](t *testing.T, data []byte) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(data, &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func structuredCatalogJSON[T any](t *testing.T, value any) T {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return decodeCatalogJSON[T](t, data)
}

func TestCatalogAndSupportPreviewAcrossProcesses(t *testing.T) {
	scenario := newGroupScenario(t)
	checkCatalogTools(t, scenario)
	for _, query := range []application.CatalogQuery{
		{Kind: "gems"}, {Kind: "classes"}, {Kind: "items"}, {Kind: "passives"},
		{Kind: "gems", Query: " rapidcastingsupport ", Limit: 1}, {Kind: "gems", Offset: 2, Limit: 2},
		{Kind: "items", Query: "no-match"}, {Kind: "passives", Offset: 10000},
	} {
		checkCatalogAdapters(t, scenario, query)
	}
	checkCatalogAdapterErrors(t, scenario)
	_, err := scenario.client.Rename(scenario.ctx, application.RenameBuild{SessionID: "main", ExpectedRevision: scenario.revision, RequestID: "after-preview", BuildName: "После предпросмотра"})
	if err != nil {
		t.Fatal(err)
	}
	scenario.expectEvent(scenario.revision+1, "build_name")
}

func checkCatalogTools(t *testing.T, s *groupScenario) {
	t.Helper()
	tools, err := s.mcp.ListTools(s.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"get_catalog", "preview_support"} {
		index := slices.IndexFunc(tools.Tools, func(tool *mcp.Tool) bool { return tool.Name == name })
		if index < 0 {
			t.Fatalf("нет инструмента %s", name)
		}
		if tools.Tools[index].Annotations == nil || !tools.Tools[index].Annotations.ReadOnlyHint {
			t.Fatal("не объявлено чтение без правок")
		}
	}
}

func checkCatalogAdapters(t *testing.T, s *groupScenario, query application.CatalogQuery) {
	t.Helper()
	grpc, err := s.client.Catalog(s.ctx, query)
	if err != nil {
		t.Fatal(err)
	}
	data := cli(t, s.ctx, 0, append([]string{"catalog", "--kind", query.Kind, "--query", query.Query, "--offset", fmt.Sprint(query.Offset), "--limit", fmt.Sprint(query.Limit)}, s.connection...)...)
	fromCLI := decodeCatalogJSON[application.CatalogPage](t, data)
	result := call(t, s.ctx, s.mcp, "get_catalog", map[string]any{"kind": query.Kind, "query": query.Query, "offset": query.Offset, "limit": query.Limit}, false)
	fromMCP := structuredCatalogJSON[application.CatalogPage](t, result.StructuredContent)
	if !reflect.DeepEqual(grpc, fromCLI) || !reflect.DeepEqual(grpc, fromMCP) {
		t.Fatalf("разные каталоги для %+v", query)
	}
}

func checkCatalogAdapterErrors(t *testing.T, s *groupScenario) {
	t.Helper()
	_, err := s.client.Catalog(s.ctx, application.CatalogQuery{Kind: "gems", Limit: 101})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatal("gRPC допустил слишком большую страницу")
	}
	call(t, s.ctx, s.mcp, "get_catalog", map[string]any{"kind": "gems", "limit": 101}, true)
	cli(t, s.ctx, 1, append([]string{"catalog", "--kind", "gems", "--limit", "101"}, s.connection...)...)
	_, err = s.client.PreviewSupport(s.ctx, application.PreviewSupport{SessionID: "main", ExpectedRevision: 1, SupportID: "Rapid Casting I"})
	if status.Code(err) != codes.Aborted {
		t.Fatal("gRPC не отклонил старую ревизию")
	}
	call(t, s.ctx, s.mcp, "preview_support", map[string]any{"support_id": "Rapid Casting I", "expected_revision": 1}, true)
	cli(t, s.ctx, 1, append([]string{"preview-support", "--session", "main", "--revision", "1", "--support", "Rapid Casting I"}, s.connection...)...)
}
