package application

import (
	"context"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/domain"
)

func (s *Service) finishMigration(ctx context.Context, store windowStore) error {
	changes := make([]Change, 0, len(s.sessions))
	for _, id := range slices.Sorted(maps.Keys(s.sessions)) {
		v := s.sessions[id]
		v.history.trim()
		w := Window{CreateID: v.createRequestID, Undo: v.history.undo, Redo: v.history.redo, Events: v.events}
		w.limit(v.snapshot)
		if !s.reserve(w.bytes(v.snapshot)) {
			return failure(ResourceExhausted, "достигнут лимит истории сборок в памяти")
		}
		v.install(v.snapshot, w)
		changes = append(changes, Change{Result: v.snapshot, State: w.persistent()})
	}
	return store.Migrate(ctx, changes)
}

func (s *Service) loadWindow(c Change) error {
	w, current := c.State, c.Result
	if c.Create != nil || c.Rename != nil || c.Apply != nil || c.Calculate != nil {
		return fmt.Errorf("лишняя команда в снимке")
	}
	if len(s.sessions) >= maxSessions || s.sessions[current.SessionID] != nil || s.requests[w.CreateID] != nil {
		return fmt.Errorf("повтор или превышение лимита сессий")
	}
	if err := w.restore(current); err != nil {
		return err
	}
	if !s.reserve(w.bytes(current)) {
		return failure(ResourceExhausted, "достигнут лимит истории сборок в памяти")
	}
	v := &session{createRequestID: w.CreateID, changed: make(chan struct{}), pending: make(map[string]*pendingCalculation)}
	v.install(current, *w)
	s.sessions[current.SessionID] = v
	s.requests[w.CreateID] = v
	return nil
}

func (w *Window) restore(current domain.Snapshot) error {
	if err := validate(current.SessionID, current.BuildName, w.CreateID); err != nil {
		return err
	}
	if len(w.Undo)+len(w.Redo) > historyLimit || current.Revision == math.MaxUint64 {
		return fmt.Errorf("неверная история сборки")
	}
	states := w.states(current)
	for _, state := range states[1:] {
		if state.SessionID != current.SessionID || state.Revision == 0 || state.Revision >= current.Revision || state.BuildXML == "" || state.CalculationJSON != "" {
			return fmt.Errorf("неверная ревизия истории")
		}
		if err := validate(state.SessionID, state.BuildName, w.CreateID); err != nil {
			return err
		}
		if _, err := ViewSnapshot(state); err != nil {
			return err
		}
	}
	return w.restoreEvents(states)
}

func (w *Window) restoreEvents(states []domain.Snapshot) error {
	current := states[0]
	n := len(w.Events)
	if n == 0 || n > maxReceipts || uint64(n) > current.Revision || current.BuildXML == "" && n > historyLimit+1 {
		return fmt.Errorf("неверное число событий")
	}
	seen := map[string]bool{}
	for i := range w.Events {
		r := &w.Events[i]
		rev := current.Revision - uint64(n-i-1)
		if seen[r.RequestID] || r.Snapshot.SessionID != current.SessionID || r.Snapshot.Revision != rev {
			return fmt.Errorf("нарушена последовательность событий")
		}
		seen[r.RequestID] = true
		if err := r.restore(states, w.CreateID); err != nil {
			return err
		}
	}
	if w.Events[n-1].Snapshot != current {
		return fmt.Errorf("события не соответствуют текущей ревизии")
	}
	return nil
}

func (r *receipt) validateCommand(createID string) error {
	v := &r.Snapshot
	if err := validate(v.SessionID, v.BuildName, r.RequestID); err != nil {
		return err
	}
	fp := r.Digest
	if v.Revision == 1 {
		if r.Kind != "created" || r.RequestID != createID {
			return fmt.Errorf("неверное событие создания")
		}
		fp = strings.TrimPrefix(fp, "source:")
	} else if r.RequestID == createID || !slices.Contains([]string{"renamed", "build_changed", "calculated"}, r.Kind) {
		return fmt.Errorf("неверная команда")
	}
	if !inputHash.MatchString(fp) {
		return fmt.Errorf("неверный отпечаток команды")
	}
	return nil
}

func (r *receipt) restore(states []domain.Snapshot, createID string) error {
	if err := r.validateCommand(createID); err != nil {
		return err
	}
	v := &r.Snapshot
	if v.BuildXML != "" || r.Slot < -1 || r.Slot >= len(states) {
		return fmt.Errorf("неверная ссылка на ревизию")
	}
	if r.Slot >= 0 {
		state := states[r.Slot]
		if state.BuildName != v.BuildName || state.BuildXML == "" {
			return fmt.Errorf("неверное имя ревизии")
		}
		v.BuildXML = state.BuildXML
	}
	_, err := ViewSnapshot(*v)
	return err
}
