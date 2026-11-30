package grpcapi

import (
	"context"
	"slices"

	pb "github.com/Hecatoncheir/pob2_engine/gen/go/pob2/v1"
	"github.com/Hecatoncheir/pob2_engine/internal/application"
	"github.com/Hecatoncheir/pob2_engine/internal/library"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (c *Client) SupportsLibraryMetadata() bool {
	return slices.Contains(c.capabilities, "library.metadata")
}

func (s *Server) GetLibraryMetadata(ctx context.Context, _ *pb.GetLibraryMetadataRequest) (*pb.GetLibraryMetadataResponse, error) {
	reader, ok := s.commands.(application.LibraryReader)
	if !ok || !reader.SupportsLibraryMetadata() {
		return nil, status.Error(codes.Unimplemented, "профиль библиотеки не подключён")
	}
	value, err := reader.LibraryMetadata(ctx)
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.GetLibraryMetadataResponse{Revision: value.Revision, SettingsJson: value.Settings}, nil
}

func (c *Client) LibraryMetadata(ctx context.Context) (library.Metadata, error) {
	value, err := c.rpc.GetLibraryMetadata(ctx, &pb.GetLibraryMetadataRequest{})
	if err != nil {
		return library.Metadata{}, err
	}
	return library.Metadata{Revision: value.GetRevision(), Settings: value.GetSettingsJson()}, nil
}
