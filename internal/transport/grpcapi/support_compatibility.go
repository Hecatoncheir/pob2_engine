package grpcapi

import (
	"context"

	pb "github.com/Hecatoncheir/pob2_engine/gen/go/pob2/v1"
	"github.com/Hecatoncheir/pob2_engine/internal/application"
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *Server) GetCompatibleSupports(ctx context.Context, req *pb.GetCompatibleSupportsRequest) (*pb.GetCompatibleSupportsResponse, error) {
	commands, ok := s.commands.(application.CompatibleSupportsCommands)
	if !ok || !commands.SupportsCompatibility() {
		return nil, status.Error(codes.Unimplemented, "проверка совместимости пока не поддерживается движком")
	}
	result, err := commands.CompatibleSupports(ctx, application.CompatibleSupportsQuery{
		SessionID: req.GetSessionId(), ExpectedRevision: req.GetExpectedRevision(),
		SkillSupportTarget: build.SkillSupportTarget{
			GroupID: req.GetGroupId(), TargetIndex: req.GetTargetIndex(), SupportID: req.GetSupportId(),
		},
	})
	if err != nil {
		return nil, rpcError(err)
	}
	reply := &pb.GetCompatibleSupportsResponse{
		Revision: result.Revision, GroupId: req.GetGroupId(), TargetIndex: req.GetTargetIndex(),
		EffectId: result.EffectID, Scope: result.Scope,
		SupportIds: result.SupportIDs, ExistingSupportIds: result.ExistingSupportIDs,
	}
	if candidate := result.Candidate; candidate != nil {
		reply.Candidate = &pb.SupportEligibility{
			SupportId: candidate.SupportID, Compatible: candidate.Compatible,
			ReasonCode: candidate.ReasonCode, Reason: candidate.Reason,
		}
	}
	if sockets := result.Sockets; sockets != nil {
		reply.Sockets = &pb.SupportSockets{
			SupportCount: sockets.SupportCount, EnabledSupportCount: sockets.EnabledSupportCount,
			SupportsAllowed: sockets.SupportsAllowed, MaxSupportGems: sockets.MaxSupportGems,
			Capacity: sockets.Capacity,
		}
	}
	return reply, nil
}
