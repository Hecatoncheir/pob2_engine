package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

type CompareSupportsQuery struct {
	SessionID        string
	ExpectedRevision uint64
	Draft            build.SupportDraft
}

type SupportComparisonView struct {
	Revision  uint64
	XMLSHA256 string
	build.SupportComparison
}

type CompareSupportsCommands interface {
	CanCompareSupports() bool
	CompareSupports(context.Context, CompareSupportsQuery) (SupportComparisonView, error)
}

type supportComparer interface {
	CompareSupports(context.Context, *build.Document, build.SupportDraft) (build.SupportComparison, error)
}

func (s *Service) CanCompareSupports() bool {
	_, ok := s.calculator.(supportComparer)
	return ok
}

func (s *Service) CompareSupports(ctx context.Context, query CompareSupportsQuery) (SupportComparisonView, error) {
	if query.ExpectedRevision == 0 {
		return SupportComparisonView{}, failure(InvalidArgument, "укажите ожидаемую ревизию")
	}
	if err := query.Draft.Validate(); err != nil {
		return SupportComparisonView{}, failure(InvalidArgument, err.Error())
	}
	doc, snapshot, err := s.buildDocumentAtRevision(ctx, query.SessionID, query.ExpectedRevision)
	if err != nil {
		return SupportComparisonView{}, err
	}
	reader, ok := s.calculator.(supportComparer)
	if !ok {
		return SupportComparisonView{}, failure(InvalidArgument, "сравнение поддержек пока не поддерживается движком")
	}
	release, err := s.acquire(ctx)
	if err != nil {
		return SupportComparisonView{}, err
	}
	defer release()
	result, err := reader.CompareSupports(ctx, doc, query.Draft)
	if err != nil {
		return SupportComparisonView{}, buildSourceError(err)
	}
	hash := sha256.Sum256([]byte(snapshot.BuildXML))
	return SupportComparisonView{
		Revision: snapshot.Revision, XMLSHA256: hex.EncodeToString(hash[:]), SupportComparison: result,
	}, nil
}
