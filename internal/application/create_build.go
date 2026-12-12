package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain"
)

type BuildSeed struct {
	ClassID *uint32
	Level   uint32
}

type BuildFactory interface {
	CreateBuild(context.Context, CreateSession, BuildSeed) (domain.Snapshot, error)
	ImportCharacter(context.Context, CreateSession, []byte) (domain.Snapshot, error)
	SupportsBuildFactory() bool
}

type buildGenerator interface {
	GenerateBuild(context.Context, *uint32, uint32) (string, error)
	GenerateCharacter(context.Context, json.RawMessage) (string, error)
}

type originalCatalogReader interface {
	OriginalCatalog(context.Context, string, string, int, int) (json.RawMessage, error)
}

func (s *Service) SupportsOriginalCatalog() bool {
	_, supported := s.calculator.(originalCatalogReader)
	return supported
}

func (s *Service) OriginalCatalog(ctx context.Context, kind, query string, offset, limit int) (json.RawMessage, error) {
	reader, ok := s.calculator.(originalCatalogReader)
	if !ok {
		return nil, failure(InvalidArgument, "каталог пока не поддерживается движком")
	}
	if offset < 0 || offset > 100000 || limit < 1 || limit > 200 || len(query) > 800 {
		return nil, failure(InvalidArgument, "некорректная страница каталога")
	}
	release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	result, err := reader.OriginalCatalog(ctx, kind, query, offset, limit)
	if err != nil {
		return nil, buildSourceError(err)
	}
	return result, nil
}

// Комментарий остаётся в исходном XML журнала. Старые версии читают этот
// журнал и экспортируют тот же XML сборки без служебного комментария.
const createSourcePrefix = "\n<!-- PoB2Engine creation SHA-256: "
const createSourceSuffix = " -->"

func sourceFingerprint(xml string) string {
	_, hash, found := strings.Cut(xml, createSourcePrefix)
	if !found || !strings.HasSuffix(hash, createSourceSuffix) {
		return ""
	}
	hash = strings.TrimSuffix(hash, createSourceSuffix)
	if len(hash) != sha256.Size*2 {
		return ""
	}
	if _, err := hex.DecodeString(hash); err != nil {
		return ""
	}
	return hash
}

func (s *Service) SupportsBuildFactory() bool {
	_, ok := s.calculator.(buildGenerator)
	return ok
}

func (s *Service) CreateBuild(ctx context.Context, cmd CreateSession, seed BuildSeed) (domain.Snapshot, error) {
	if seed.Level < 1 || seed.Level > 100 {
		return domain.Snapshot{}, failure(InvalidArgument, "уровень должен быть от 1 до 100")
	}
	return s.createGenerated(ctx, cmd, "create-build", seed, func(generator buildGenerator) (string, error) {
		return generator.GenerateBuild(ctx, seed.ClassID, seed.Level)
	})
}

func (s *Service) ImportCharacter(ctx context.Context, cmd CreateSession, data []byte) (domain.Snapshot, error) {
	var character map[string]json.RawMessage
	if len(data) > build.MaxXMLSize || json.Unmarshal(data, &character) != nil || len(character) == 0 {
		return domain.Snapshot{}, failure(InvalidArgument, "нужен JSON-объект персонажа размером до 1 МиБ")
	}
	return s.createGenerated(ctx, cmd, "import-character", character, func(generator buildGenerator) (string, error) {
		return generator.GenerateCharacter(ctx, data)
	})
}

func (s *Service) createGenerated(ctx context.Context, cmd CreateSession, kind string, input any, prepare func(buildGenerator) (string, error)) (domain.Snapshot, error) {
	if err := validate(cmd.SessionID, cmd.BuildName, cmd.RequestID); err != nil {
		return domain.Snapshot{}, err
	}
	key, err := fingerprint(kind, input)
	if err != nil {
		return domain.Snapshot{}, err
	}
	digest := sha256.Sum256([]byte(key))
	hash := hex.EncodeToString(digest[:])
	s.mu.RLock()
	previous, err := s.creationResult(cmd, hash)
	s.mu.RUnlock()
	if err != nil {
		return domain.Snapshot{}, err
	}
	if previous != nil {
		return *previous, nil
	}
	cmd.XML, err = s.generateXML(ctx, prepare)
	if err != nil {
		return domain.Snapshot{}, err
	}
	cmd.XML += createSourcePrefix + hash + createSourceSuffix
	return s.create(ctx, cmd, cmd.XML, hash)
}

func (s *Service) generateXML(ctx context.Context, prepare func(buildGenerator) (string, error)) (string, error) {
	generator, ok := s.calculator.(buildGenerator)
	if !ok {
		return "", failure(InvalidArgument, "операция пока не поддерживается движком")
	}
	release, err := s.acquire(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	xml, err := prepare(generator)
	if err != nil {
		return "", buildSourceError(err)
	}
	if xml == "" {
		return "", failure(CalculationFailure, "PoB не вернул XML сборки")
	}
	return xml, nil
}

func buildSourceError(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	var invalid interface{ InvalidBuildInput() bool }
	if errors.As(err, &invalid) && invalid.InvalidBuildInput() {
		return failure(InvalidArgument, err.Error())
	}
	return failure(CalculationFailure, err.Error())
}
