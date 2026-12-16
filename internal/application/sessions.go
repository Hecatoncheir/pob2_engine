package application

import (
	"context"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain"
	"github.com/Hecatoncheir/pob2_engine/internal/gamedata"
)

const (
	maxSessions = 1024
)

var identifier = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

type CreateSession struct {
	SessionID string `json:"session_id"`
	BuildName string `json:"build_name"`
	RequestID string `json:"request_id"`
	XML       string `json:"xml,omitempty"`
}

type RenameBuild struct {
	SessionID        string `json:"session_id"`
	BuildName        string `json:"build_name"`
	ExpectedRevision uint64 `json:"expected_revision"`
	RequestID        string `json:"request_id"`
}

// Commands — общий контракт для локального сервиса и удалённого клиента.
type Commands interface {
	Create(context.Context, CreateSession) (domain.Snapshot, error)
	Snapshot(context.Context, string) (domain.Snapshot, error)
	Rename(context.Context, RenameBuild) (domain.Snapshot, error)
}

type session struct {
	mu              sync.Mutex
	snapshot        domain.Snapshot
	createRequestID string
	pending         map[string]*pendingCalculation
	history         sessionHistory
	events          []receipt
	bytes           int64
	changed         chan struct{}
}

// Service публикует изменения в памяти после подтверждения журнала, если он задан.
type Service struct {
	mu         sync.RWMutex
	sessions   map[string]*session
	requests   map[string]*session
	journal    Journal
	dataOnce   sync.Once
	data       *gamedata.Dataset
	calculator calculation.Calculator
	libraryDir string
	dataError  error
	admission  chan struct{}
	workers    chan struct{}
	retained   atomic.Int64
	legacy     bool
}

func NewService() *Service {
	return &Service{sessions: make(map[string]*session), requests: make(map[string]*session), admission: make(chan struct{}, 20), workers: make(chan struct{}, 4)}
}

func NewServiceWithCalculator(calculator calculation.Calculator) *Service {
	s := NewService()
	s.calculator = calculator
	return s
}

func validate(sessionID, name, requestID string) error {
	if !identifier.MatchString(sessionID) || !identifier.MatchString(requestID) {
		return failure(InvalidArgument, "session_id и request_id: 1–128 символов ASCII, буквы, цифры, точка, дефис или подчёркивание; первый символ — буква или цифра")
	}
	if !utf8.ValidString(name) || strings.TrimSpace(name) == "" || len(name) > 512 {
		return failure(InvalidArgument, "название сборки должно содержать 1–512 байт корректного UTF-8")
	}
	return nil
}

func (s *Service) Create(ctx context.Context, cmd CreateSession) (domain.Snapshot, error) {
	if sourceFingerprint(cmd.XML) != "" {
		return domain.Snapshot{}, failure(InvalidArgument, "XML содержит служебный комментарий движка")
	}
	return s.create(ctx, cmd, cmd.XML, "")
}

func (s *Service) create(ctx context.Context, cmd CreateSession, xml, inputHash string) (domain.Snapshot, error) {
	if err := validate(cmd.SessionID, cmd.BuildName, cmd.RequestID); err != nil {
		return domain.Snapshot{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return domain.Snapshot{}, err
	}
	previous, err := s.creationResult(cmd, inputHash)
	if err != nil {
		return domain.Snapshot{}, err
	}
	if previous != nil {
		return *previous, nil
	}
	return s.commitCreation(ctx, cmd, xml)
}

// Требует блокировку s.mu. Для подготовленного XML сравнивает исходную команду.
func (s *Service) creationResult(cmd CreateSession, inputHash string) (*domain.Snapshot, error) {
	if previous, ok := s.requests[cmd.RequestID]; ok {
		previous.mu.Lock()
		defer previous.mu.Unlock()
		first := previous.events[0]
		if first.Snapshot.Revision != 1 || first.Snapshot.SessionID != cmd.SessionID || first.Snapshot.BuildName != cmd.BuildName || first.Digest != creationDigest(cmd, inputHash) {
			return nil, failure(RequestConflict, "Команда создания отличается или её ревизия уже вышла из истории. Получите текущий снимок.")
		}
		return &first.Snapshot, nil
	}
	if _, ok := s.sessions[cmd.SessionID]; ok {
		return nil, failure(AlreadyExists, "сессия уже существует")
	}
	if len(s.sessions) >= maxSessions {
		return nil, failure(ResourceExhausted, "достигнут лимит сессий")
	}
	return nil, nil
}

func creationDigest(cmd CreateSession, input string) string {
	if input == "" {
		input = sourceFingerprint(cmd.XML)
	}
	if input != "" {
		return "source:" + input
	}
	return digest(cmd.XML)
}

func (s *Service) commitCreation(ctx context.Context, cmd CreateSession, xml string) (domain.Snapshot, error) {
	event, err := creationEvent(cmd, xml)
	if err != nil {
		return domain.Snapshot{}, err
	}
	v := &session{createRequestID: cmd.RequestID, pending: make(map[string]*pendingCalculation), changed: make(chan struct{})}
	change := Change{Create: &cmd, Result: event.Snapshot}
	if err := s.commitEvent(ctx, v, change, receipt{Event: event, Digest: creationDigest(cmd, "")}); err != nil {
		return domain.Snapshot{}, err
	}
	s.sessions[cmd.SessionID] = v
	s.requests[cmd.RequestID] = v
	return event.Snapshot, nil
}

func creationEvent(cmd CreateSession, xml string) (Event, error) {
	initial := domain.Snapshot{SessionID: cmd.SessionID, BuildName: cmd.BuildName, Revision: 1}
	event := Event{Snapshot: initial, Kind: "created", RequestID: cmd.RequestID}
	if xml == "" {
		return event, nil
	}
	doc, err := build.Parse([]byte(xml))
	if err != nil {
		return Event{}, failure(InvalidArgument, err.Error())
	}
	event.Snapshot, err = withBuildDocument(initial, doc)
	if err != nil {
		return Event{}, err
	}
	fields, err := changedBuildFields("", doc)
	if err != nil {
		return Event{}, failure(InvalidArgument, err.Error())
	}
	event.ChangedFields = "build_name," + fields
	return event, nil
}

func (s *Service) find(id string) (*session, error) {
	if !identifier.MatchString(id) {
		return nil, failure(InvalidArgument, "некорректный session_id")
	}
	s.mu.RLock()
	value, ok := s.sessions[id]
	s.mu.RUnlock()
	if !ok {
		return nil, failure(NotFound, "сессия не найдена")
	}
	return value, nil
}

func (s *Service) Snapshot(ctx context.Context, id string) (domain.Snapshot, error) {
	value, err := s.find(id)
	if err != nil {
		return domain.Snapshot{}, err
	}
	value.mu.Lock()
	defer value.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return domain.Snapshot{}, err
	}
	return value.snapshot, nil
}

func (s *Service) Rename(ctx context.Context, cmd RenameBuild) (domain.Snapshot, error) {
	if err := validate(cmd.SessionID, cmd.BuildName, cmd.RequestID); err != nil {
		return domain.Snapshot{}, err
	}
	value, err := s.find(cmd.SessionID)
	if err != nil {
		return domain.Snapshot{}, err
	}
	value.mu.Lock()
	defer value.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return domain.Snapshot{}, err
	}
	fp, err := fingerprint("rename", cmd)
	if err != nil {
		return domain.Snapshot{}, err
	}
	if replay, ok, err := requestResult(value, cmd.RequestID, fp); ok || err != nil {
		return replay, err
	}
	if _, ok := value.pending[cmd.RequestID]; ok {
		return domain.Snapshot{}, failure(RequestConflict, "request_id занят расчётом")
	}
	if err := checkRevision(ctx, value, cmd.ExpectedRevision); err != nil {
		return domain.Snapshot{}, err
	}
	result := value.snapshot
	result.BuildName = cmd.BuildName
	result.Revision++
	change := Change{Rename: &cmd, Result: result}
	if err := s.commitBuild(ctx, value, cmd.RequestID, fp, "renamed", "build_name", change); err != nil {
		return domain.Snapshot{}, err
	}
	return result, nil
}
