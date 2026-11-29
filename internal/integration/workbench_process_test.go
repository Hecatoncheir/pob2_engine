package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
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

func TestLuaWorkbenchAcrossGRPCAndMCP(t *testing.T) {
	if os.Getenv("POB2_ENGINE_POB_DIR") == "" {
		t.Skip("для проверки Lua укажите POB2_ENGINE_POB_DIR")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	workbench, token, closeWorker := startWorkbenchGRPC(t, ctx)
	if _, err := workbench.ListWorkbenchTools(ctx, &pb.ListWorkbenchToolsRequest{}); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("запрос без токена: %v", err)
	}
	ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token)
	mcpClient := openMCP(t, ctx, "workbench")
	xml, err := os.ReadFile(filepath.Join("..", "..", "testdata", "reference", "fireball.xml"))
	if err != nil {
		t.Fatal(err)
	}
	compareWorkbenchCall(t, ctx, workbench, mcpClient, "pob_import_xml", map[string]any{"xml": string(xml)})
	compareWorkbenchCall(t, ctx, workbench, mcpClient, "pob_check_build", nil)
	checkWorkbenchSupportCache(t, ctx, workbench, mcpClient, string(xml))
	checkWorkbenchSelectedSupport(t, ctx, workbench, mcpClient)
	compareWorkbenchCall(t, ctx, workbench, mcpClient, "pob_render_image", map[string]any{"view": "overview", "width": 880, "height": 640})
	closeWorker()
}

func checkWorkbenchSelectedSupport(t *testing.T, ctx context.Context, workbench pb.WorkbenchServiceClient, mcpClient *mcp.ClientSession) {
	t.Helper()
	before := compareWorkbenchCall(t, ctx, workbench, mcpClient, "pob_export_xml", nil)
	args := map[string]any{
		"groupId": 1, "targetIndex": 1, "supportId": "Metadata/Items/Gems/SkillGemPierceSupport",
		"gems": []map[string]any{
			{"id": "Metadata/Items/Gems/SkillGemFlameWall"},
			{"id": "Metadata/Items/Gems/SkillGemFireball", "sourceIndex": 1},
		},
	}
	wall := compareWorkbenchCall(t, ctx, workbench, mcpClient, "pob_gem_supports", args)
	args["targetIndex"] = 2
	fireball := compareWorkbenchCall(t, ctx, workbench, mcpClient, "pob_gem_supports", args)
	wallResult := decodeSupportEligibility(t, wall, "FlameWallPlayer")
	fireballResult := decodeSupportEligibility(t, fireball, "FireballPlayer")
	if wallResult.Compatible || wallResult.ReasonCode != "INCOMPATIBLE_SKILL" || !fireballResult.Compatible {
		t.Fatalf("выбор умения в черновике: Flame Wall %+v, Fireball %+v", wallResult, fireballResult)
	}
	after := compareWorkbenchCall(t, ctx, workbench, mcpClient, "pob_export_xml", nil)
	if !reflect.DeepEqual(before.GetResultJson(), after.GetResultJson()) ||
		before.GetRevision() != wall.GetRevision() || before.GetRevision() != fireball.GetRevision() ||
		before.GetRevision() != after.GetRevision() {
		t.Fatal("проверка черновика изменила рабочую копию или её ревизию")
	}
}

func decodeSupportEligibility(t *testing.T, reply *pb.CallWorkbenchToolResponse, effectID string) build.SupportEligibility {
	t.Helper()
	var result struct {
		EffectID  string
		Candidate build.SupportEligibility
	}
	if err := json.Unmarshal(reply.GetResultJson(), &result); err != nil || result.EffectID != effectID {
		t.Fatalf("неверное умение в черновике: %s, %v", result.EffectID, err)
	}
	return result.Candidate
}

func checkWorkbenchSupportCache(t *testing.T, ctx context.Context, workbench pb.WorkbenchServiceClient, mcpClient *mcp.ClientSession, xml string) {
	t.Helper()
	before := compareWorkbenchCall(t, ctx, workbench, mcpClient, "pob_export_xml", nil)
	const skill = "Metadata/Items/Gems/SkillGemFireball"
	const support = "Metadata/Items/Gems/SkillGemControlledDestructionSupport"
	gems := []map[string]any{{"id": skill, "sourceIndex": 1}}
	arguments := map[string]any{
		"groupId": 1, "targetIndex": 1, "supportId": support, "gems": gems,
	}
	supportArgs := map[string]any{"groupId": 1, "gems": gems}
	compatible := compareWorkbenchCall(t, ctx, workbench, mcpClient, "pob_gem_supports", supportArgs)
	preview := compareWorkbenchCall(t, ctx, workbench, mcpClient, "pob_preview_support", arguments)
	arguments["supportId"] = "Metadata/Items/Gems/SkillGemElementalFocusSupport"
	alternative := compareWorkbenchCall(t, ctx, workbench, mcpClient, "pob_preview_support", arguments)
	arguments["supportId"] = support
	repeated := compareWorkbenchCall(t, ctx, workbench, mcpClient, "pob_preview_support", arguments)
	rechecked := compareWorkbenchCall(t, ctx, workbench, mcpClient, "pob_gem_supports", supportArgs)
	after := compareWorkbenchCall(t, ctx, workbench, mcpClient, "pob_export_xml", nil)
	checkWorkbenchSupportPreview(t, before, preview, after)
	checkWorkbenchSupportPreview(t, before, alternative, after)
	checkWorkbenchSupportPreview(t, before, repeated, after)
	if !bytes.Equal(preview.GetResultJson(), repeated.GetResultJson()) || !bytes.Equal(compatible.GetResultJson(), rechecked.GetResultJson()) {
		t.Fatal("повторный предпросмотр использовал состояние предыдущего запроса")
	}
	arguments["gems"] = []map[string]any{{"id": skill, "sourceIndex": 1, "level": 8}}
	changed := compareWorkbenchCall(t, ctx, workbench, mcpClient, "pob_preview_support", arguments)
	checkWorkbenchSupportPreview(t, before, changed, after)
	if bytes.Equal(changed.GetResultJson(), preview.GetResultJson()) {
		t.Fatal("предпросмотр проигнорировал изменённый уровень камня")
	}
	checkWorkbenchSupportRevision(t, ctx, workbench, mcpClient, xml, arguments)
}

func checkWorkbenchSupportRevision(t *testing.T, ctx context.Context, workbench pb.WorkbenchServiceClient, mcpClient *mcp.ClientSession, xml string, arguments map[string]any) {
	t.Helper()
	disabled := strings.Replace(xml, `mainActiveSkill="1" enabled="true"`, `mainActiveSkill="1" enabled="false"`, 1)
	if disabled == xml {
		t.Fatal("не найдена активная группа эталона")
	}
	compareWorkbenchCall(t, ctx, workbench, mcpClient, "pob_import_xml", map[string]any{"xml": disabled})
	input, err := json.Marshal(arguments)
	if err != nil {
		t.Fatal(err)
	}
	reply, err := workbench.CallWorkbenchTool(ctx, &pb.CallWorkbenchToolRequest{Name: "pob_preview_support", ArgumentsJson: input})
	if err != nil || reply.GetError().GetCode() != "INVALID_REQUEST" {
		t.Fatalf("предпросмотр не отклонил выключенную группу новой ревизии: %v / %v", err, reply.GetError())
	}
	call(t, ctx, mcpClient, "pob_preview_support", arguments, true)
	imported := compareWorkbenchCall(t, ctx, workbench, mcpClient, "pob_import_xml", map[string]any{"xml": xml})
	restarted := compareWorkbenchCall(t, ctx, workbench, mcpClient, "pob_preview_support", arguments)
	if restarted.GetRevision() != imported.GetRevision() {
		t.Fatal("после ошибки предпросмотр использовал старую ревизию")
	}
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
	type payload struct {
		Revision uint64         `json:"revision"`
		Result   map[string]any `json:"result"`
	}
	other := structuredCatalogJSON[payload](t, mcpReply.StructuredContent)
	result := decodeCatalogJSON[map[string]any](t, reply.GetResultJson())
	if name == "pob_export_xml" {
		result["xml"] = workbenchBuildModel(t, result["xml"])
		other.Result["xml"] = workbenchBuildModel(t, other.Result["xml"])
	}
	if reply.GetRevision() != other.Revision || !reflect.DeepEqual(result, other.Result) {
		t.Fatalf("ответы рабочей копии через gRPC и MCP различаются для %s", name)
	}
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
	if before.GetRevision() != preview.GetRevision() || before.GetRevision() != after.GetRevision() ||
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
