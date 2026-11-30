package application

import (
	"context"
	"fmt"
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
	maxRequests = 4096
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

type creation struct {
	command CreateSession
	result  domain.Snapshot
}

type rename struct {
	command RenameBuild
	result  domain.Snapshot
}

type session struct {
	mu              sync.Mutex
	snapshot        domain.Snapshot
	createRequestID string
	requests        map[string]rename
	buildRequests   map[string]buildRequest
	pending         map[string]*pendingCalculation
	history         sessionHistory
	events          []Event
	changed         chan struct{}
}

// Service публикует изменения в памяти после подтверждения журнала, если он задан.
type Service struct {
	mu         sync.RWMutex
	sessions   map[string]*session
	requests   map[string]creation
	journal    Journal
	dataOnce   sync.Once
	data       *gamedata.Dataset
	calculator calculation.Calculator
	libraryDir string
	dataError  error
	admission  chan struct{}
	workers    chan struct{}
	retained   atomic.Int64
}

func NewService() *Service {
	return &Service{sessions: make(map[string]*session), requests: make(map[string]creation), admission: make(chan struct{}, 20), workers: make(chan struct{}, 4)}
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
		if !sameCreation(previous.command, cmd, inputHash) {
			return nil, failure(RequestConflict, "request_id уже использован другой командой создания")
		}
		return &previous.result, nil
	}
	if _, ok := s.sessions[cmd.SessionID]; ok {
		return nil, failure(AlreadyExists, "сессия уже существует")
	}
	if len(s.sessions) >= maxSessions || len(s.requests) >= maxRequests {
		return nil, failure(ResourceExhausted, "достигнут лимит сессий или команд")
	}
	return nil, nil
}

func sameCreation(original, cmd CreateSession, inputHash string) bool {
	if inputHash == "" {
		return original == cmd
	}
	return original.SessionID == cmd.SessionID && original.BuildName == cmd.BuildName &&
		sourceFingerprint(original.XML) == inputHash
}

func (s *Service) commitCreation(ctx context.Context, cmd CreateSession, xml string) (domain.Snapshot, error) {
	event, err := creationEvent(cmd, xml)
	if err != nil {
		return domain.Snapshot{}, err
	}
	result := event.Snapshot
	retainedBytes := int64(1024 + len(cmd.SessionID) + len(cmd.RequestID) + len(cmd.BuildName) + len(cmd.XML) + len(result.BuildXML))
	if !s.reserve(retainedBytes) {
		return domain.Snapshot{}, failure(ResourceExhausted, "достигнут лимит истории в памяти")
	}
	if err := s.persist(ctx, Change{Create: &cmd, Result: result}); err != nil {
		s.retained.Add(-retainedBytes)
		return domain.Snapshot{}, err
	}
	s.sessions[cmd.SessionID] = &session{snapshot: result, createRequestID: cmd.RequestID, requests: make(map[string]rename),
		buildRequests: make(map[string]buildRequest), pending: make(map[string]*pendingCalculation),
		events: []Event{event}, changed: make(chan struct{})}
	s.requests[cmd.RequestID] = creation{command: cmd, result: result}
	return result, nil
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
	if cmd.RequestID == value.createRequestID {
		return domain.Snapshot{}, failure(RequestConflict, "request_id уже использован для создания сессии")
	}
	if _, ok := value.buildRequests[cmd.RequestID]; ok {
		return domain.Snapshot{}, failure(RequestConflict, "request_id уже использован другой командой")
	}
	if _, ok := value.pending[cmd.RequestID]; ok {
		return domain.Snapshot{}, failure(RequestConflict, "request_id занят расчётом")
	}
	if previous, ok := value.requests[cmd.RequestID]; ok {
		if previous.command != cmd {
			return domain.Snapshot{}, failure(RequestConflict, "request_id уже использован другой правкой")
		}
		return previous.result, nil
	}
	if cmd.ExpectedRevision != value.snapshot.Revision {
		return domain.Snapshot{}, failure(RevisionConflict, fmt.Sprintf("ожидалась ревизия %d, текущая %d", cmd.ExpectedRevision, value.snapshot.Revision))
	}
	if len(value.requests)+len(value.buildRequests) >= maxRequests {
		return domain.Snapshot{}, failure(ResourceExhausted, "достигнут лимит команд сессии")
	}
	result := value.snapshot
	result.BuildName = cmd.BuildName
	result.Revision++
	retainedBytes := int64(1024 + len(cmd.SessionID) + len(cmd.RequestID) + len(cmd.BuildName))
	if !s.reserve(retainedBytes) {
		return domain.Snapshot{}, failure(ResourceExhausted, "достигнут лимит истории в памяти")
	}
	if err := s.persist(ctx, Change{Rename: &cmd, Result: result}); err != nil {
		s.retained.Add(-retainedBytes)
		return domain.Snapshot{}, err
	}
	previousName := value.snapshot.BuildName
	value.history.record(value.snapshot, result)
	value.snapshot = result
	value.requests[cmd.RequestID] = rename{command: cmd, result: value.snapshot}
	value.events = append(value.events, Event{Snapshot: result, Kind: "renamed", RequestID: cmd.RequestID, PreviousBuildName: previousName})
	close(value.changed)
	value.changed = make(chan struct{})
	return value.snapshot, nil
}
