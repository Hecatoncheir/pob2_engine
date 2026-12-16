package application

import (
	"context"
	"crypto/sha256"
	"fmt"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/domain"
)

// Документы и подтверждения разделены. Пересчёт не вытесняет правку из отмены.
// Для повтора команд достаточно хранить их отпечатки и ссылку на один из XML.
const maxReceipts = 6

type receipt struct {
	Event
	Digest string
	Slot   int
}

type Window struct {
	CreateID string
	Undo     []domain.Snapshot
	Redo     []domain.Snapshot
	Events   []receipt
}

type windowStore interface {
	Legacy() bool
	Migrate(context.Context, []Change) error
}

func digest(data string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(data))) }

func (h *sessionHistory) advance(before domain.Snapshot, c Change) {
	switch {
	case c.Create != nil || c.Calculate != nil:
		return
	case c.Apply != nil && c.Apply.HistoryAction != "":
		h.confirmMove(c.Apply.HistoryAction, before)
	default:
		h.record(before, c.Result)
	}
}

func (h *sessionHistory) trim() {
	// При переносе из старого журнала оставляем ближайшие действия в обе стороны.
	if len(h.undo)+len(h.redo) <= historyLimit {
		return
	}
	keep := min(len(h.undo), historyLimit)
	if len(h.redo) > 0 {
		keep = min(keep, historyLimit-1)
	}
	h.undo = slices.Clone(h.undo[len(h.undo)-keep:])
	h.redo = slices.Clone(h.redo[len(h.redo)-(historyLimit-keep):])
}

func (w Window) states(current domain.Snapshot) []domain.Snapshot {
	return slices.Concat([]domain.Snapshot{current}, w.Undo, w.Redo)
}

func (w Window) bytes(current domain.Snapshot) int64 {
	n := 0
	for _, state := range w.states(current) {
		n += len(state.BuildXML) + 1024
	}
	for _, r := range w.Events {
		n += len(r.Snapshot.CalculationJSON) + 1024
	}
	return int64(n)
}

func slotFor(states []domain.Snapshot, snapshot domain.Snapshot) int {
	if snapshot.BuildXML == "" {
		return -1
	}
	return slices.IndexFunc(states, func(v domain.Snapshot) bool {
		return v.BuildXML == snapshot.BuildXML && v.BuildName == snapshot.BuildName
	})
}

// Не оставляем ссылок на отменённую ветку после новой правки.
func (w *Window) limit(current domain.Snapshot) {
	states := w.states(current)
	limit := maxReceipts
	if current.BuildXML == "" {
		limit = historyLimit + 1

	}
	start := max(0, len(w.Events)-limit)
	for i := len(w.Events) - 1; i >= start; i-- {
		r := &w.Events[i]
		r.Slot = slotFor(states, r.Snapshot)
		if r.Slot < 0 && r.Snapshot.BuildXML != "" {
			start = i + 1
			break
		}
	}
	w.Events = slices.Clone(w.Events[start:])
}

func (w Window) persistent() *Window {
	w.Events = slices.Clone(w.Events)
	for i := range w.Events {
		w.Events[i].Snapshot.BuildXML = ""
	}
	return &w
}

func (v *session) nextWindow(c Change, e receipt, legacy bool) Window {
	h := sessionHistory{undo: slices.Clone(v.history.undo), redo: slices.Clone(v.history.redo)}
	h.advance(v.snapshot, c)
	if !legacy {
		h.trim()
	}
	w := Window{CreateID: v.createRequestID, Undo: h.undo, Redo: h.redo, Events: append(slices.Clone(v.events), e)}
	w.limit(c.Result)
	return w
}

func (v *session) install(result domain.Snapshot, w Window) {
	v.snapshot = result
	v.history = sessionHistory{undo: w.Undo, redo: w.Redo}
	v.events = w.Events
	v.bytes = w.bytes(result)
	close(v.changed)
	v.changed = make(chan struct{})
}

func (s *Service) commitEvent(ctx context.Context, v *session, c Change, e receipt) error {
	w := v.nextWindow(c, e, s.legacy)
	delta := w.bytes(c.Result) - v.bytes
	if !s.legacy && delta > 0 && !s.reserve(delta) {
		return failure(ResourceExhausted, "достигнут лимит истории сборок в памяти")
	}
	if _, ok := s.journal.(windowStore); ok {
		c.State = w.persistent()
	}
	if err := s.persist(ctx, c); err != nil {
		if !s.legacy && delta > 0 {
			s.retained.Add(-delta)
		}
		return err
	}
	if !s.legacy && delta < 0 {
		s.retained.Add(delta)
	}
	v.install(c.Result, w)
	return nil
}
