package application

import (
	"context"
	"fmt"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

type progressionNormalizer interface {
	NormalizeProgression(context.Context, *build.Document) (*build.Document, error)
}

func (s *Service) SupportsProgression() bool {
	_, supported := s.calculator.(progressionNormalizer)
	return supported
}

func (s *Service) editProgression(ctx context.Context, source *build.Document, edit build.Edit) (*build.Document, error) {
	if err := build.ValidateEdit(edit); err != nil {
		return nil, err
	}
	normalizer, supported := s.calculator.(progressionNormalizer)
	if !supported {
		return nil, fmt.Errorf("для применения этапа требуется поддержка этой операции движком")
	}
	candidate, err := build.Parse([]byte(edit.Progression.CandidateXML))
	if err != nil {
		return nil, err
	}
	normalized, err := normalizer.NormalizeProgression(ctx, candidate)
	if err != nil {
		return nil, err
	}
	return source.ConfirmProgression(candidate, normalized, *edit.Progression)
}
