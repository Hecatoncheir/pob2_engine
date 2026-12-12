package grpcapi

import (
	"context"

	pb "github.com/Hecatoncheir/pob2_engine/gen/go/pob2/v1"
	"github.com/Hecatoncheir/pob2_engine/internal/application"
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *Server) CompareSupports(ctx context.Context, req *pb.CompareSupportsRequest) (*pb.CompareSupportsResponse, error) {
	commands, ok := s.commands.(application.CompareSupportsCommands)
	if !ok || !commands.CanCompareSupports() {
		return nil, status.Error(codes.Unimplemented, "сравнение поддержек пока не поддерживается движком")
	}
	draft := build.SupportDraft{
		GroupID: int(req.GetGroupId()), Gems: readSkillGroupGems(req.GetGems()),
		TargetIndex: int(req.GetTargetIndex()), SupportIDs: req.GetSupportIds(),
	}
	result, err := commands.CompareSupports(ctx, application.CompareSupportsQuery{
		SessionID: req.GetSessionId(), ExpectedRevision: req.GetExpectedRevision(), Draft: draft,
	})
	if err != nil {
		return nil, rpcError(err)
	}
	reply := &pb.CompareSupportsResponse{
		Revision: result.Revision, XmlSha256: result.XMLSHA256, EffectId: result.EffectID, BeforeDps: result.Before,
	}
	for _, row := range result.Results {
		reply.Results = append(reply.Results, wireSupportComparison(row))
	}
	return reply, nil
}

func wireSupportComparison(row build.SupportComparisonResult) *pb.SupportComparisonVariant {
	result := &pb.SupportComparisonVariant{SupportId: row.SupportID}
	if row.Error != nil {
		result.Outcome = &pb.SupportComparisonVariant_Error{
			Error: &pb.SupportComparisonFailure{Code: row.Error.Code, Message: row.Error.Message},
		}
		return result
	}
	result.Outcome = &pb.SupportComparisonVariant_Metrics{
		Metrics: &pb.SupportComparisonMetrics{AfterDps: row.After, DeltaDps: row.Delta, Warnings: row.Warnings},
	}
	return result
}
