package application

import (
	"context"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

type CompatibleSupportsQuery struct {
	SessionID        string
	ExpectedRevision uint64
	build.SkillSupportTarget
}

type CompatibleSupportsView struct {
	Revision uint64
	build.CompatibleSupports
}

type CompatibleSupportsCommands interface {
	SupportsCompatibility() bool
	CompatibleSupports(context.Context, CompatibleSupportsQuery) (CompatibleSupportsView, error)
}

type supportCompatibilityReader interface {
	CompatibleSupports(context.Context, *build.Document, build.SkillSupportTarget) (build.CompatibleSupports, error)
}

func (s *Service) SupportsCompatibility() bool {
	_, ok := s.calculator.(supportCompatibilityReader)
	return ok
}

func (s *Service) CompatibleSupports(ctx context.Context, query CompatibleSupportsQuery) (CompatibleSupportsView, error) {
	if query.ExpectedRevision == 0 || query.GroupID == 0 || query.TargetIndex == 0 {
		return CompatibleSupportsView{}, failure(InvalidArgument, "укажите ожидаемую ревизию, группу и позицию умения")
	}
	if err := (build.AddSupportEdit{SupportID: query.SupportID}).ValidateID(); err != nil {
		return CompatibleSupportsView{}, failure(InvalidArgument, err.Error())
	}
	doc, snapshot, err := s.buildDocumentAtRevision(ctx, query.SessionID, query.ExpectedRevision)
	if err != nil {
		return CompatibleSupportsView{}, err
	}
	reader, ok := s.calculator.(supportCompatibilityReader)
	if !ok {
		return CompatibleSupportsView{}, failure(InvalidArgument, "проверка совместимости пока не поддерживается движком")
	}
	release, err := s.acquire(ctx)
	if err != nil {
		return CompatibleSupportsView{}, err
	}
	defer release()
	result, err := reader.CompatibleSupports(ctx, doc, query.SkillSupportTarget)
	if err != nil {
		return CompatibleSupportsView{}, buildSourceError(err)
	}
	return CompatibleSupportsView{Revision: snapshot.Revision, CompatibleSupports: result}, nil
}
