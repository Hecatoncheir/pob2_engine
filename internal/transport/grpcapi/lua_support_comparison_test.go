package grpcapi

import (
	"context"
	"crypto/sha256"
	"fmt"
	"math"
	"reflect"
	"testing"

	pb "github.com/Hecatoncheir/pob2_engine/gen/go/pob2/v1"
	"github.com/Hecatoncheir/pob2_engine/internal/application"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

const (
	flameWallID             = "Metadata/Items/Gems/SkillGemFlameWall"
	fireballID              = "Metadata/Items/Gems/SkillGemFireball"
	controlledDestructionID = "Metadata/Items/Gems/SkillGemControlledDestructionSupport"
	elementalFocusID        = "Metadata/Items/Gems/SkillGemElementalFocusSupport"
)

func TestLuaCompareSupportsOnConfirmedRevision(t *testing.T) {
	service, client, ctx := luaAcceptanceService(t)
	const id = "support-comparison"
	openLuaAcceptanceSession(t, ctx, client, service, id, "witch-flame-wall-fireball.xml")
	before, err := client.Snapshot(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	request := &pb.CompareSupportsRequest{
		SessionId: id, ExpectedRevision: before.Revision, GroupId: 1, TargetIndex: 2,
		Gems: []*pb.SkillGroupGem{
			{Id: flameWallID, Level: 1, SourceIndex: 1},
			{Id: fireballID, Level: 4, Quality: 10, SourceIndex: 2},
			{Id: rapidCastingID, Level: 1, SourceIndex: 3},
		},
		SupportIds: []string{"unknown", controlledDestructionID, rapidCastingID, elementalFocusID,
			fireballID, pierceID, "unknown-again", controlledDestructionID},
	}
	reply, err := client.rpc.CompareSupports(ctx, request)
	expectedHash := fmt.Sprintf("%x", sha256.Sum256([]byte(before.BuildXML)))
	if err != nil || reply.GetRevision() != before.Revision || reply.GetXmlSha256() != expectedHash ||
		reply.GetEffectId() != "FireballPlayer" || reply.GetBeforeDps() <= 0 {
		t.Fatalf("неверный исходный снимок или умение: %v, %v", reply, err)
	}
	checkBatchResults(t, request, reply)
	after, err := client.Snapshot(ctx, id)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("сравнение изменило сборку: %v", err)
	}
	checkBatchRevisionAndLimit(t, ctx, client, request)
}

func checkBatchResults(t *testing.T, request *pb.CompareSupportsRequest, reply *pb.CompareSupportsResponse) {
	t.Helper()
	wantErrors := []string{"UNKNOWN_SUPPORT_ID", "", "ALREADY_IN_GROUP", "", "NOT_A_SUPPORT", "", "UNKNOWN_SUPPORT_ID", ""}
	rows := reply.GetResults()
	if len(rows) != len(wantErrors) {
		t.Fatalf("ожидалось восемь ответов, получено %d", len(rows))
	}
	for index, code := range wantErrors {
		checkBatchResult(t, rows[index], request.GetSupportIds()[index], code, reply.GetBeforeDps())
	}
	if !proto.Equal(rows[1], rows[7]) || rows[1].GetMetrics().GetAfterDps() <= reply.GetBeforeDps() {
		t.Fatal("повтор поддержки после других вариантов дал иные показатели")
	}
}

func TestLuaCompareSupportsForNewGroup(t *testing.T) {
	service, client, ctx := luaAcceptanceService(t)
	const id = "support-comparison-new-group"
	openLuaAcceptanceSession(t, ctx, client, service, id, "fireball.xml")
	reply, err := client.rpc.CompareSupports(ctx, &pb.CompareSupportsRequest{
		SessionId: id, ExpectedRevision: 2, TargetIndex: 1,
		Gems:       []*pb.SkillGroupGem{{Id: flameWallID, Level: 1}},
		SupportIds: []string{pierceID, rapidCastingID},
	})
	if err != nil || reply.GetEffectId() != "FlameWallPlayer" || len(reply.GetResults()) != 2 {
		t.Fatalf("сравнение новой группы: %v, %v", reply, err)
	}
	checkBatchResult(t, reply.GetResults()[0], pierceID, "INCOMPATIBLE_SKILL", reply.GetBeforeDps())
	checkBatchResult(t, reply.GetResults()[1], rapidCastingID, "", reply.GetBeforeDps())
}

func TestLuaSupportComparisonsKeepSessionsIsolated(t *testing.T) {
	service, client, ctx := luaAcceptanceService(t)
	for _, scenario := range []struct {
		id, fixture, gem string
		level            uint32
	}{
		{"first", "fireball.xml", fireballID, 1},
		{"second", "witch-flame-wall-fireball.xml", flameWallID, 4},
	} {
		openLuaAcceptanceSession(t, ctx, client, service, scenario.id, scenario.fixture)
		request := &pb.CompareSupportsRequest{
			SessionId: scenario.id, ExpectedRevision: 2, TargetIndex: 1,
			Gems:       []*pb.SkillGroupGem{{Id: scenario.gem, Level: scenario.level}},
			SupportIds: []string{rapidCastingID},
		}
		before, err := client.rpc.CompareSupports(ctx, request)
		if err != nil {
			t.Fatal(err)
		}
		t.Run(scenario.id, func(t *testing.T) {
			t.Parallel()
			after, err := client.rpc.CompareSupports(ctx, request)
			if err != nil || !proto.Equal(before, after) {
				t.Fatalf("параллельный расчёт отличается от отдельного: ожидается %v, получено %v, ошибка %v", before, after, err)
			}
		})
	}
}

func checkBatchResult(t *testing.T, row *pb.SupportComparisonVariant, id, code string, before float64) {
	t.Helper()
	if row.GetSupportId() != id || row.GetError().GetCode() != code {
		t.Fatalf("неверный ответ для %s: %v", id, row)
	}
	if code != "" {
		if row.GetError().GetMessage() == "" || row.GetMetrics() != nil {
			t.Fatalf("неверная ошибка для %s: %v", id, row)
		}
		return
	}
	metrics := row.GetMetrics()
	if metrics == nil || metrics.AfterDps == nil || metrics.DeltaDps == nil ||
		math.Abs(metrics.GetAfterDps()-before-metrics.GetDeltaDps()) > 1e-8 {
		t.Fatalf("неверные показатели для %s: %v", id, row)
	}
}

func checkBatchRevisionAndLimit(t *testing.T, ctx context.Context, client *Client, request *pb.CompareSupportsRequest) {
	t.Helper()
	ninth := proto.CloneOf(request)
	ninth.SupportIds = append(ninth.SupportIds, pierceID)
	if _, err := client.rpc.CompareSupports(ctx, ninth); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("принята девятая поддержка: %v", err)
	}
	_, err := client.Rename(ctx, application.RenameBuild{
		SessionID: request.GetSessionId(), ExpectedRevision: request.GetExpectedRevision(),
		BuildName: "Новая ревизия", RequestID: "rename",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.rpc.CompareSupports(ctx, request); status.Code(err) != codes.Aborted {
		t.Fatalf("принята неактуальная ревизия: %v", err)
	}
}
