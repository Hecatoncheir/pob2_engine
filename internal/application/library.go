package application

import (
	"context"
	"path/filepath"

	"github.com/Hecatoncheir/pob2_engine/internal/library"
)

type LibraryReader interface {
	SupportsLibraryMetadata() bool
	LibraryMetadata(context.Context) (library.Metadata, error)
}

// ConfigureLibraryMetadata вызывается владельцем профиля перед запуском RPC.
func (s *Service) ConfigureLibraryMetadata(root string) {
	if filepath.IsAbs(root) {
		s.libraryDir = root
	}
}

func (s *Service) SupportsLibraryMetadata() bool {
	return s.libraryDir != ""
}

func (s *Service) LibraryMetadata(ctx context.Context) (library.Metadata, error) {
	if err := ctx.Err(); err != nil {
		return library.Metadata{}, err
	}
	if !s.SupportsLibraryMetadata() {
		return library.Metadata{}, failure(NotFound, "для этого сервера не указан профиль библиотеки PoB II")
	}
	value, err := library.Read(s.libraryDir)
	if err != nil {
		return library.Metadata{}, failure(StorageFailure, err.Error())
	}
	return value, nil
}
