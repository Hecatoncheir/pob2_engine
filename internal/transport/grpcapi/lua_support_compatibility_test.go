package grpcapi

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	pb "github.com/Hecatoncheir/pob2_engine/gen/go/pob2/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	pierceID       = "Metadata/Items/Gems/SkillGemPierceSupport"
	rapidCastingID = "Metadata/Items/Gems/SkillGemRapidCastingSupport"
)

func TestLuaSelectedSupportCompatibility(t *testing.T) {
	service, client, ctx := luaAcceptanceService(t)
	const id = "selected-support"
	mcpClient := openLuaAcceptanceSession(t, ctx, client, service, id, "witch-flame-wall-fireball.xml")
	before, err := client.Snapshot(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	request := &pb.GetCompatibleSupportsRequest{
		SessionId: id, ExpectedRevision: before.Revision, GroupId: 1, TargetIndex: 1, SupportId: pierceID,
	}
	wall := checkSupportTarget(t, ctx, client, request, "FlameWallPlayer", "group", "INCOMPATIBLE_SKILL")
	request.TargetIndex = 2
	fireball := checkSupportTarget(t, ctx, client, request, "FireballPlayer", "group", "")
	for _, result := range []*pb.GetCompatibleSupportsResponse{wall, fireball} {
		if !slices.Equal(result.GetExistingSupportIds(), []string{rapidCastingID}) {
			t.Fatalf("не найдена общая поддержка группы: %v", result.GetExistingSupportIds())
		}
		sockets := result.GetSockets()
		if sockets == nil || sockets.GetSupportCount() != 1 || sockets.GetEnabledSupportCount() != 1 ||
			!sockets.GetSupportsAllowed() || sockets.GetMaxSupportGems() != 5 || sockets.Capacity != nil {
			t.Fatalf("неверная вместимость группы: %v", sockets)
		}
	}
	request.SupportId = rapidCastingID
	checkSupportTarget(t, ctx, client, request, "FireballPlayer", "group", "ALREADY_IN_GROUP")
	request.TargetIndex = 3
	if _, err := client.rpc.GetCompatibleSupports(ctx, request); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("вместо активного умения принят камень поддержки: %v", err)
	}
	after, err := client.Snapshot(ctx, id)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("проверка совместимости изменила снимок: %v", err)
	}
	updated := callLuaTool(t, ctx, mcpClient, "edit_build", map[string]any{
		"expected_revision": before.Revision, "request_id": "change-level",
		"edit": map[string]any{"level": map[string]int{"level": 91}},
	})
	request.TargetIndex = 2
	if _, err := client.rpc.GetCompatibleSupports(ctx, request); status.Code(err) != codes.Aborted {
		t.Fatalf("проверка приняла ревизию до внешней правки: %v", err)
	}
	request.ExpectedRevision, request.SupportId = updated.Revision, pierceID
	checkSupportTarget(t, ctx, client, request, "FireballPlayer", "group", "")
}

func TestLuaItemSupportCompatibility(t *testing.T) {
	service, client, ctx := luaAcceptanceService(t)
	const id = "item-support"
	mcpClient := openLuaAcceptanceSession(t, ctx, client, service, id, "fireball.xml")
	const wand = "Item Class: Wands\nRarity: Normal\nWithered Wand\n--------\nItem Level: 1\n--------\nGrants Skill: Level 1 Chaos Bolt\n"
	equipped := callLuaTool(t, ctx, mcpClient, "edit_build", map[string]any{
		"expected_revision": 2, "request_id": "equip-wand",
		"edit": map[string]any{"equipment": map[string]string{"slot": "Weapon 1", "raw": wand}},
	})
	group, effect, scope := itemSupportTarget(t, ctx, client, id, equipped.Revision)
	selected := callLuaTool(t, ctx, mcpClient, "edit_build", map[string]any{
		"expected_revision": equipped.Revision, "request_id": "select-chaos-bolt",
		"edit": map[string]any{"skill_choice": map[string]any{"control": "groups", "option_id": group}},
	})
	assertSelectedSkill(t, ctx, client, id, selected.Revision, group)
	request := &pb.GetCompatibleSupportsRequest{
		SessionId: id, ExpectedRevision: selected.Revision, GroupId: group, TargetIndex: 1, SupportId: rapidCastingID,
	}
	checkSupportTarget(t, ctx, client, request, effect, scope, "")
	supported := callLuaTool(t, ctx, mcpClient, "edit_build", map[string]any{
		"expected_revision": selected.Revision, "request_id": "support-chaos-bolt",
		"edit": map[string]any{"skill_group": map[string]any{
			"group_id": group, "gems": []map[string]any{
				{"id": effect, "level": 1, "quality": 0, "source_index": 1},
				{"id": rapidCastingID, "level": 1, "quality": 0},
			},
		}},
	})
	request.ExpectedRevision = supported.Revision
	request.GroupId, _, _ = itemSupportTarget(t, ctx, client, id, supported.Revision)
	result := checkSupportTarget(t, ctx, client, request, effect, scope, "ALREADY_IN_GROUP")
	if !slices.Equal(result.GetExistingSupportIds(), []string{rapidCastingID}) {
		t.Fatalf("не найдена поддержка в гнезде жезла: %v", result.GetExistingSupportIds())
	}
}

func assertSelectedSkill(t *testing.T, ctx context.Context, client *Client, id string, revision uint64, group uint32) {
	t.Helper()
	report, err := client.BuildReport(ctx, id, revision)
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Snapshot struct {
			BuildInfo struct{ Groups struct{ Selected uint32 } }
		}
	}
	if err := json.Unmarshal(report.Report, &data); err != nil {
		t.Fatal(err)
	}
	if data.Snapshot.BuildInfo.Groups.Selected != group {
		t.Fatalf("после чтения сохранённого XML выбрана группа %d вместо %d", data.Snapshot.BuildInfo.Groups.Selected, group)
	}
}

func checkSupportTarget(t *testing.T, ctx context.Context, client *Client, request *pb.GetCompatibleSupportsRequest, effect, scope, reason string) *pb.GetCompatibleSupportsResponse {
	t.Helper()
	reply, err := client.rpc.GetCompatibleSupports(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	if reply.GetRevision() != request.GetExpectedRevision() || reply.GetGroupId() != request.GetGroupId() ||
		reply.GetTargetIndex() != request.GetTargetIndex() || reply.GetEffectId() != effect || reply.GetScope() != scope {
		t.Fatalf("проверено другое умение: %v", reply)
	}
	checkSupportEligibility(t, reply, request.GetSupportId(), reason)
	return reply
}

func checkSupportEligibility(t *testing.T, reply *pb.GetCompatibleSupportsResponse, supportID, reason string) {
	t.Helper()
	candidate := reply.GetCandidate()
	compatible := reason == ""
	if candidate.GetSupportId() != supportID || candidate.GetCompatible() != compatible ||
		candidate.GetReasonCode() != reason || (candidate.GetReason() == "") != compatible ||
		slices.Contains(reply.GetSupportIds(), supportID) != compatible {
		t.Fatalf("неверный результат для %s: %v", supportID, candidate)
	}
}

func itemSupportTarget(t *testing.T, ctx context.Context, client *Client, id string, revision uint64) (uint32, string, string) {
	t.Helper()
	report, err := client.BuildReport(ctx, id, revision)
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Groups []struct {
			ID           uint32
			Source       string
			SupportScope string
			Gems         []struct{ Name, SkillID string }
		}
	}
	if err := json.Unmarshal(report.Report, &data); err != nil {
		t.Fatal(err)
	}
	for _, group := range data.Groups {
		if group.Source != "" && len(group.Gems) > 0 && group.Gems[0].Name == "Chaos Bolt" {
			if group.SupportScope != "skill" && group.SupportScope != "slot" {
				t.Fatalf("умение от жезла не принимает поддержки: %+v", group)
			}
			return group.ID, group.Gems[0].SkillID, group.SupportScope
		}
	}
	t.Fatal("в отчёте нет Chaos Bolt от жезла")
	return 0, "", ""
}
