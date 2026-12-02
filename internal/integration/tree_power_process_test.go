package integration_test

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	pb "github.com/Hecatoncheir/pob2_engine/gen/go/pob2/v1"
	"github.com/Hecatoncheir/pob2_engine/internal/application"
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestLuaTreePowerAcrossProcesses(t *testing.T) {
	if os.Getenv("POB2_ENGINE_POB_DIR") == "" {
		t.Skip("для проверки Lua укажите POB2_ENGINE_POB_DIR")
	}
	t.Setenv("POB2_ENGINE_CALCULATOR", "lua")
	s := newBuildScenarioWithTimeout(t, "tree-specs/warrior-witch.xml", 90*time.Second)
	before := supportSnapshot(t, s)
	catalog, err := s.client.TreePower(s.ctx, "main", s.revision, build.TreePowerQuery{})
	if err != nil || !slices.Contains(catalog.Metrics, build.TreePowerMetric{ID: "Life", Label: "Life"}) {
		t.Fatal("в каталоге PoB нет здоровья", err)
	}
	query := build.TreePowerQuery{Metric: "Life", MaxDistance: 8, Allocation: "unallocated"}
	view := comparePowerTransports(t, s, query)
	if view.Metric == nil || view.Metric.ID != query.Metric || len(view.Entries) == 0 {
		t.Fatal("Lua не вернул влияние узлов на здоровье")
	}
	for _, entry := range view.Entries {
		if entry.Allocated || entry.Distance > query.MaxDistance || entry.Power == 0 {
			t.Fatalf("в отчёт попал узел вне фильтра: %+v", entry)
		}
	}
	query.IncludeScene = true
	colored, err := s.client.TreePower(s.ctx, "main", s.revision, query)
	if err != nil || !slices.Equal(rankedPowerEntries(colored.Entries), view.Entries) {
		t.Fatal("отрисовка изменила расчёт влияния", err)
	}
	checkSkillHeatmap(t, colored.Scene)
	checkTreePowerStream(t, s, query, colored)
	checkTreePowerCancellation(t, s)
	if !reflect.DeepEqual(supportSnapshot(t, s), before) {
		t.Fatal("расчёт влияния изменил состояние сборки")
	}
}

func checkSkillHeatmap(t *testing.T, scene *build.TreeScene) {
	t.Helper()
	checkTreeScene(t, scene)
	for _, command := range scene.Commands {
		if !strings.Contains(command.File, "/skills") || len(command.Color) != 4 {
			continue
		}
		r, g, b := command.Color[0], command.Color[1], command.Color[2]
		if r != g || g != b {
			return
		}
	}
	t.Fatal("первая тепловая карта должна выделять цветом неназначенные узлы, дающие здоровье")
}

func checkTreePowerStream(t *testing.T, s *groupScenario, query build.TreePowerQuery, want application.TreePowerView) {
	t.Helper()
	stream, err := s.client.WatchTreePower(s.ctx, "main", s.revision, query)
	if err != nil {
		t.Fatal(err)
	}
	var last uint32
	progressSeen := false
	for {
		event, err := stream.Recv()
		if err != nil {
			t.Fatal(err)
		}
		switch value := event.GetUpdate().(type) {
		case *pb.WatchTreePowerResponse_Progress:
			if value.Progress < last || value.Progress > 100 {
				t.Fatalf("неверный ход расчёта Lua: %d после %d", value.Progress, last)
			}
			last = value.Progress
			progressSeen = true
		case *pb.WatchTreePowerResponse_Result:
			if !progressSeen {
				t.Fatal("подписка не показала ход расчёта")
			}
			if value.Result.GetRevision() != want.Revision || len(value.Result.GetEntries()) != len(want.Entries) || value.Result.GetScene().GetAssetId() != want.Scene.AssetID {
				t.Fatal("результат подписки отличается от расчёта влияния")
			}
			if _, err := stream.Recv(); err != io.EOF {
				t.Fatal("подписка не закрылась после результата", err)
			}
			return
		}
	}
}

func comparePowerTransports(t *testing.T, s *groupScenario, query build.TreePowerQuery) application.TreePowerView {
	t.Helper()
	view, err := s.client.TreePower(s.ctx, "main", s.revision, query)
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"tree-power", "--session", "main", "--revision", fmt.Sprint(s.revision), "--metric", query.Metric,
		"--max-distance", fmt.Sprint(query.MaxDistance), "--allocation", query.Allocation}
	fromCLI := decodeCatalogJSON[application.TreePowerView](t, cli(t, s.ctx, 0, append(args, s.connection...)...))
	answer := call(t, s.ctx, s.mcp, "get_tree_power", map[string]any{
		"expected_revision": s.revision, "metric": query.Metric, "max_distance": query.MaxDistance, "allocation": query.Allocation,
	}, false)
	fromMCP := structuredCatalogJSON[application.TreePowerView](t, answer.StructuredContent)
	view.Entries = rankedPowerEntries(view.Entries)
	fromCLI.Entries = rankedPowerEntries(fromCLI.Entries)
	fromMCP.Entries = rankedPowerEntries(fromMCP.Entries)
	if !reflect.DeepEqual(view, fromCLI) || !reflect.DeepEqual(view, fromMCP) {
		t.Fatal("CLI, MCP и gRPC вернули разное влияние узлов")
	}
	return view
}

// PoB сортирует по влиянию. У равных значений порядок между запусками Lua может различаться.
func rankedPowerEntries(entries []build.TreePowerEntry) []build.TreePowerEntry {
	rows := slices.Clone(entries)
	for first := 0; first < len(rows); {
		end := first + 1
		for end < len(rows) && rows[end].Power == rows[first].Power {
			end++
		}
		slices.SortFunc(rows[first:end], func(a, b build.TreePowerEntry) int {
			return cmp.Compare(a.ID, b.ID)
		})
		first = end
	}
	return rows
}

func TestRankedPowerEntries(t *testing.T) {
	a := build.TreePowerEntry{ID: 2, Power: 21, Distance: 4}
	b := build.TreePowerEntry{ID: 1, Power: 21, Distance: 5}
	c := build.TreePowerEntry{ID: 3, Power: 10}
	want := []build.TreePowerEntry{b, a, c}
	if !slices.Equal(rankedPowerEntries([]build.TreePowerEntry{a, b, c}), want) {
		t.Fatal("перестановка равных значений изменила сравнение")
	}
	if slices.Equal(rankedPowerEntries([]build.TreePowerEntry{c, b, a}), want) {
		t.Fatal("сравнение пропустило изменение порядка разных значений")
	}
	a.Distance++
	if slices.Equal(rankedPowerEntries([]build.TreePowerEntry{b, a, c}), want) {
		t.Fatal("сравнение пропустило изменение данных узла")
	}
}

func checkTreePowerCancellation(t *testing.T, s *groupScenario) {
	t.Helper()
	ctx, cancel := context.WithTimeout(s.ctx, 100*time.Millisecond)
	defer cancel()
	query := build.TreePowerQuery{Metric: "FullDPS"}
	if _, err := s.client.TreePower(ctx, "main", s.revision, query); status.Code(err) != codes.DeadlineExceeded {
		t.Fatal("отмена расчёта влияния не дошла до клиента", err)
	}
	streamCtx, stopStream := context.WithCancel(s.ctx)
	defer stopStream()
	stream, err := s.client.WatchTreePower(streamCtx, "main", s.revision, query)
	if err != nil {
		t.Fatal(err)
	}
	if started, err := stream.Recv(); err != nil || started.GetUpdate() == nil {
		t.Fatal("подписка не началась", err)
	}
	stopStream()
	if _, err := stream.Recv(); status.Code(err) != codes.Canceled {
		t.Fatal("закрытие подписки не отменило расчёт", err)
	}
	if _, err := s.client.BuildReport(s.ctx, "main", s.revision); err != nil {
		t.Fatal("отмена помешала чтению отчёта общей сборки", err)
	}
}
