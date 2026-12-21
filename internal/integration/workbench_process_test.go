package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"reflect"
	"testing"
	"time"

	pb "github.com/Hecatoncheir/pob2_engine/gen/go/pob2/v1"
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/transport/grpcapi"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestNativeWorkbenchAcrossGRPCAndMCP(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	workbench, token, closeWorker := startWorkbenchGRPC(t, ctx)
	if _, err := workbench.ListWorkbenchTools(ctx, &pb.ListWorkbenchToolsRequest{}); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("запрос без токена: %v", err)
	}
	ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token)
	mcpClient := openMCP(t, ctx, "workbench")
	defer closeWorker()
	compareWorkbenchCall(t, ctx, workbench, mcpClient, "pob_create_build", map[string]any{"classId": 6, "level": 22})
	item := map[string]any{"raw": "Rarity: Normal\nIron Ring\n--------\n+21 to Strength", "slot": "Ring 1"}
	compareWorkbenchCall(t, ctx, workbench, mcpClient, "pob_compare_item", item)
	compareWorkbenchCall(t, ctx, workbench, mcpClient, "pob_trade_analyze_build", map[string]any{"slots": []string{"Ring 1"}})
	compareWorkbenchCall(t, ctx, workbench, mcpClient, "pob_trade_compare_items", map[string]any{
		"items": []any{map[string]any{"id": "1", "slot": "Ring 1", "raw": item["raw"], "price": 1}},
		"goal":  "cost", "budget": 2, "targets": map[string]any{"Str": 30}, "optimize": true,
	})
	compareWorkbenchCall(t, ctx, workbench, mcpClient, "pob_equip_item", item)
	compareWorkbenchCall(t, ctx, workbench, mcpClient, "pob_tree_action", map[string]any{"action": "allocate", "id": 3936})
	reply := compareWorkbenchCall(t, ctx, workbench, mcpClient, "pob_check_build", nil)
	var result struct {
		Report struct {
			Stats  map[string]float64
			Source string
		}
	}
	if err := json.Unmarshal(reply.GetResultJson(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Report.Source != "ggg-native" || result.Report.Stats["Str"] != 36 || result.Report.Stats["tree.melee"] != 10 {
		t.Fatal(result)
	}
	compareWorkbenchCall(t, ctx, workbench, mcpClient, "pob_export_xml", nil)
	compareWorkbenchCall(t, ctx, workbench, mcpClient, "pob_render_image", map[string]any{"view": "overview", "width": 880, "height": 640})
}

func startWorkbenchGRPC(t *testing.T, ctx context.Context) (pb.WorkbenchServiceClient, string, func()) {
	t.Helper()
	cmd := exec.CommandContext(ctx, binary, "workbench", "--grpc")
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})
	var ready grpcapi.WorkbenchReady
	if err := json.NewDecoder(output).Decode(&ready); err != nil {
		t.Fatal(err)
	}
	channel, err := grpc.NewClient(ready.Address, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = channel.Close() })
	return pb.NewWorkbenchServiceClient(channel), ready.Token, func() {
		t.Helper()
		_ = input.Close()
		if err := cmd.Wait(); err != nil {
			t.Fatalf("рабочий процесс не завершился после EOF: %v", err)
		}
	}
}

func compareWorkbenchCall(t *testing.T, ctx context.Context, client pb.WorkbenchServiceClient, tools *mcp.ClientSession, name string, arguments map[string]any) *pb.CallWorkbenchToolResponse {
	t.Helper()
	input, err := json.Marshal(arguments)
	if err != nil {
		t.Fatal(err)
	}
	reply, err := client.CallWorkbenchTool(ctx, &pb.CallWorkbenchToolRequest{Name: name, ArgumentsJson: input})
	if err != nil || reply.GetError() != nil {
		t.Fatalf("gRPC %s: %v / %v", name, err, reply.GetError())
	}
	mcpReply := call(t, ctx, tools, name, arguments, false)
	checkWorkbenchReplies(t, name, reply, mcpReply)
	if name == "pob_render_image" {
		if len(mcpReply.Content) == 0 {
			t.Fatal("MCP не вернул изображение")
		}
		image, _ := mcpReply.Content[len(mcpReply.Content)-1].(*mcp.ImageContent)
		if image == nil || !bytes.HasPrefix(reply.GetPng(), []byte("\x89PNG\r\n\x1a\n")) || !bytes.Equal(reply.GetPng(), image.Data) {
			t.Fatal("gRPC и MCP вернули разные изображения")
		}
	}
	return reply
}

func checkWorkbenchReplies(t *testing.T, name string, grpcReply *pb.CallWorkbenchToolResponse, mcpReply *mcp.CallToolResult) {
	t.Helper()
	other := structuredCatalogJSON[struct {
		Revision uint64         `json:"revision"`
		Result   map[string]any `json:"result"`
	}](t, mcpReply.StructuredContent)
	result := decodeCatalogJSON[map[string]any](t, grpcReply.GetResultJson())
	switch name {
	case "pob_export_xml":
		result["xml"] = workbenchBuildModel(t, result["xml"])
		other.Result["xml"] = workbenchBuildModel(t, other.Result["xml"])
	case "pob_compare_supports":
		// Разные процессы Lua могут сериализовать один XML с разным порядком атрибутов.
		delete(result, "xmlSha256")
		delete(other.Result, "xmlSha256")
	}
	if grpcReply.GetRevision() != other.Revision || !reflect.DeepEqual(result, other.Result) {
		t.Fatalf("ответы рабочей копии через gRPC и MCP различаются для %s", name)
	}
}

func checkWorkbenchSupportPreview(t *testing.T, before, preview, after *pb.CallWorkbenchToolResponse) {
	t.Helper()
	result := decodeCatalogJSON[struct {
		Source string  `json:"source"`
		Before float64 `json:"before"`
		After  float64 `json:"after"`
		Delta  float64 `json:"delta"`
	}](t, preview.GetResultJson())
	if result.Source != "original-lua" || result.Before <= 0 || result.After <= result.Before || result.Delta != result.After-result.Before {
		t.Fatalf("неверный предпросмотр поддержки: %+v", result)
	}
	checkWorkbenchUnchanged(t, before, preview, after)
}

func checkWorkbenchUnchanged(t *testing.T, before, result, after *pb.CallWorkbenchToolResponse) {
	t.Helper()
	if before.GetRevision() != result.GetRevision() || before.GetRevision() != after.GetRevision() ||
		!bytes.Equal(before.GetResultJson(), after.GetResultJson()) {
		t.Fatal("предпросмотр изменил текущую сборку или ревизию")
	}
}

func workbenchBuildModel(t *testing.T, value any) build.Model {
	t.Helper()
	xml, ok := value.(string)
	if !ok {
		t.Fatal("нет экспортированного XML")
	}
	document, err := build.Parse([]byte(xml))
	if err != nil {
		t.Fatal(err)
	}
	model, err := document.Model()
	if err != nil {
		t.Fatal(err)
	}
	return model
}
