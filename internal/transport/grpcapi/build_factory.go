package grpcapi

import (
	"context"
	"encoding/json"
	"sync"

	pb "github.com/Hecatoncheir/pob2_engine/gen/go/pob2/v1"
	"github.com/Hecatoncheir/pob2_engine/internal/application"
	"github.com/Hecatoncheir/pob2_engine/internal/domain"
	"github.com/Hecatoncheir/pob2_engine/internal/workbench"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type originalCatalog interface {
	OriginalCatalog(context.Context, string, string, int, int) (json.RawMessage, error)
	SupportsOriginalCatalog() bool
}

func (s *Server) appendOriginalPoBCapabilities(values []string) []string {
	if s.buildFactory() != nil {
		values = append(values, "build.create", "build.import_character")
	}
	if reader, ok := s.commands.(originalCatalog); ok && reader.SupportsOriginalCatalog() {
		values = append(values, "catalog.original")
	}
	if reader, ok := s.commands.(application.CompatibleSupportsCommands); ok && reader.SupportsCompatibility() {
		values = append(values, "catalog.compatible_supports")
	}
	if reader, ok := s.commands.(application.CompareSupportsCommands); ok && reader.CanCompareSupports() {
		values = append(values, "catalog.compare_supports")
	}
	return values
}

func (s *Server) GetOriginalCatalog(ctx context.Context, req *pb.GetOriginalCatalogRequest) (*pb.GetOriginalCatalogResponse, error) {
	reader, ok := s.commands.(originalCatalog)
	if !ok || !reader.SupportsOriginalCatalog() {
		return nil, status.Error(codes.Unimplemented, "каталог требует исходного Lua PoB")
	}
	kind, limit := req.GetKind(), req.GetLimit()
	if kind == "" {
		kind = "gems"
	}
	if limit == 0 {
		limit = 50
	}
	result, err := reader.OriginalCatalog(ctx, kind, req.GetQuery(), int(req.GetOffset()), int(limit))
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.GetOriginalCatalogResponse{CatalogJson: result}, nil
}

var previewToolNames = sync.OnceValue(func() []string {
	manifest, err := workbench.Manifest()
	if err != nil {
		return nil
	}
	var names []string
	for _, tool := range manifest {
		if workbench.Supports(tool.Name) {
			names = append(names, tool.Name)
		}
	}
	return names
})

func (s *Server) CreateBuild(ctx context.Context, req *pb.CreateBuildRequest) (*pb.CreateBuildResponse, error) {
	factory := s.buildFactory()
	if factory == nil {
		return nil, status.Error(codes.Unimplemented, "создание сборки требует исходного Lua PoB")
	}
	cmd := application.CreateSession{SessionID: req.GetSessionId(), BuildName: req.GetBuildName(), RequestID: req.GetRequestId()}
	message, err := createdBuild(factory.CreateBuild(ctx, cmd, application.BuildSeed{ClassID: req.ClassId, Level: req.GetLevel()}))
	if err != nil {
		return nil, err
	}
	return &pb.CreateBuildResponse{Snapshot: message}, nil
}

func (s *Server) ImportCharacter(ctx context.Context, req *pb.ImportCharacterRequest) (*pb.ImportCharacterResponse, error) {
	factory := s.buildFactory()
	if factory == nil {
		return nil, status.Error(codes.Unimplemented, "импорт персонажа требует исходного Lua PoB")
	}
	cmd := application.CreateSession{SessionID: req.GetSessionId(), BuildName: req.GetBuildName(), RequestID: req.GetRequestId()}
	message, err := createdBuild(factory.ImportCharacter(ctx, cmd, req.GetCharacterJson()))
	if err != nil {
		return nil, err
	}
	return &pb.ImportCharacterResponse{Snapshot: message}, nil
}

func (s *Server) buildFactory() application.BuildFactory {
	factory, ok := s.commands.(application.BuildFactory)
	if !ok || !factory.SupportsBuildFactory() {
		return nil
	}
	return factory
}

func createdBuild(value domain.Snapshot, err error) (*pb.SessionSnapshot, error) {
	if err != nil {
		return nil, rpcError(err)
	}
	message, err := snapshot(value)
	return message, rpcError(err)
}
