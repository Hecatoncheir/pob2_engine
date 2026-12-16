package application

import (
	"context"
	"fmt"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain"
)

const historyLimit = 2
const legacyHistoryLimit = 50 // Только для воспроизведения команд формата 2.

type BuildHistory struct {
	Revision uint64 `json:"revision"`
	Undo     int    `json:"undo"`
	Redo     int    `json:"redo"`
}

type HistoryReader interface {
	SupportsBuildHistory() bool
	History(context.Context, string) (BuildHistory, error)
}

func (*Service) SupportsBuildHistory() bool { return true }

type sessionHistory struct {
	undo []domain.Snapshot
	redo []domain.Snapshot
}

func (s *Service) History(ctx context.Context, id string) (BuildHistory, error) {
	value, err := s.find(id)
	if err != nil {
		return BuildHistory{}, err
	}
	value.mu.Lock()
	defer value.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return BuildHistory{}, err
	}
	return BuildHistory{
		Revision: value.snapshot.Revision,
		Undo:     len(value.history.undo),
		Redo:     len(value.history.redo),
	}, nil
}

func saveHistory(states *[]domain.Snapshot, snapshot domain.Snapshot) {
	snapshot.CalculationJSON = ""
	snapshot.CalculatedFromRevision = 0
	if len(*states) == legacyHistoryLimit {
		copy(*states, (*states)[1:])
		(*states)[legacyHistoryLimit-1] = snapshot
		return
	}
	*states = append(*states, snapshot)
}

func (h *sessionHistory) record(before, after domain.Snapshot) {
	if before.BuildXML == "" || before.BuildXML == after.BuildXML && before.BuildName == after.BuildName {
		return
	}
	saveHistory(&h.undo, before)
	h.redo = nil
}

func (h *sessionHistory) stacks(action string) (source, destination *[]domain.Snapshot) {
	if action == "undo" {
		return &h.undo, &h.redo
	}
	return &h.redo, &h.undo
}

func (h *sessionHistory) confirmMove(action string, before domain.Snapshot) {
	source, destination := h.stacks(action)
	last := len(*source) - 1
	(*source)[last] = domain.Snapshot{}
	*source = (*source)[:last]
	saveHistory(destination, before)
}

func historyResult(value *session, action string) (domain.Snapshot, string, string, error) {
	source, _ := value.history.stacks(action)
	if len(*source) == 0 {
		return domain.Snapshot{}, "", "", failure(InvalidArgument, "в истории нет этой операции")
	}
	target := (*source)[len(*source)-1]
	current := value.snapshot
	current.Revision++
	current.BuildName = target.BuildName
	if target.BuildXML == current.BuildXML {
		return current, "renamed", "build_name", nil
	}
	doc, err := build.Parse([]byte(target.BuildXML))
	if err != nil {
		return domain.Snapshot{}, "", "", err
	}
	fields, err := changedBuildFields(current.BuildXML, doc)
	if err != nil {
		return domain.Snapshot{}, "", "", err
	}
	current.BuildXML = target.BuildXML
	current.InputSHA256 = target.InputSHA256
	current.BuildRevision = current.Revision
	current.CalculationJSON, current.CalculatedFromRevision = "", 0
	return current, "build_changed", fields, nil
}

func (s *Service) applyHistory(ctx context.Context, value *session, cmd ApplyBuild, fp string, saved *domain.Snapshot) (domain.Snapshot, error) {
	value.mu.Lock()
	defer value.mu.Unlock()
	before, replay, err := applySnapshot(ctx, value, cmd, fp)
	if replay && saved != nil {
		return domain.Snapshot{}, fmt.Errorf("повтор команды истории в журнале")
	}
	if replay || err != nil {
		return before, err
	}
	result, kind, fields, err := historyResult(value, cmd.HistoryAction)
	if err != nil {
		return domain.Snapshot{}, err
	}
	if saved != nil && *saved != result {
		return domain.Snapshot{}, fmt.Errorf("сохранённый результат истории не соответствует исходной правке")
	}
	change := Change{Apply: &cmd, Result: result}
	if err := s.commitBuild(ctx, value, cmd.RequestID, fp, kind, fields, change); err != nil {
		return domain.Snapshot{}, err
	}
	return result, nil
}
