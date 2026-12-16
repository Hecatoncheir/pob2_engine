package storage

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/application"
	"github.com/Hecatoncheir/pob2_engine/internal/domain"
)

func fillHistory(t *testing.T, s *application.Service, id string) domain.Snapshot {
	t.Helper()
	xml, err := os.ReadFile("../../testdata/reference/fireball.xml")
	if err != nil {
		t.Fatal(err)
	}
	v, err := s.Create(t.Context(), application.CreateSession{SessionID: id, BuildName: "Начало", RequestID: "create-" + id, XML: string(xml)})
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 20; i++ {
		v, err = s.Rename(t.Context(), application.RenameBuild{SessionID: id, BuildName: fmt.Sprint(i), RequestID: fmt.Sprint(i), ExpectedRevision: v.Revision})
		if err != nil {
			t.Fatal(err)
		}
	}
	return v
}

func checkHistory(t *testing.T, s *application.Service, id string, undo, redo int) {
	t.Helper()
	h, err := s.History(t.Context(), id)
	if err != nil || h.Undo != undo || h.Redo != redo {
		t.Fatalf("история %+v, ошибка %v", h, err)
	}
}

func move(t *testing.T, s *application.Service, v domain.Snapshot, action, name string) domain.Snapshot {
	t.Helper()
	next, err := s.Apply(t.Context(), application.ApplyBuild{SessionID: v.SessionID, RequestID: fmt.Sprintf("%s-%d", action, v.Revision), ExpectedRevision: v.Revision, HistoryAction: action})
	if err != nil || next.BuildName != name || next.Revision != v.Revision+1 {
		t.Fatalf("ошибка %s, ревизия %d именем %s: %v", action, next.Revision, next.BuildName, err)
	}
	return next
}

func TestThreeStatesPerSessionAcrossRestart(t *testing.T) {
	base := t.TempDir()
	j, s := openService(t, base, "bounded")
	v := fillHistory(t, s, "one")
	other := fillHistory(t, s, "two")
	for i := range 8 {
		var err error
		v, err = s.Calculate(t.Context(), application.CalculateBuild{SessionID: "one", RequestID: fmt.Sprintf("calc-%d", i), ExpectedRevision: v.Revision})
		if err != nil {
			t.Fatal(err)
		}
	}
	checkHistory(t, s, "one", 2, 0)
	if err := j.Close(); err != nil {
		t.Fatal(err)
	}
	info, err := Verify(t.Context(), j.Path())
	if err != nil || info.Records != 2 {
		t.Fatalf("не по одной записи на сборку: %+v %v", info, err)
	}
	j, s = openService(t, base, "bounded")
	checkResume(t, s, v)
	v = move(t, s, v, "undo", "19")
	checkHistory(t, s, "one", 1, 1)
	if err := j.Close(); err != nil {
		t.Fatal(err)
	}
	_, s = openService(t, base, "bounded")
	checkHistory(t, s, "one", 1, 1)
	checkHistory(t, s, "two", 2, 0)
	if got, err := s.Snapshot(t.Context(), "two"); err != nil || got != other {
		t.Fatal("изменена другая сессия")
	}
	checkUndoBoundary(t, s, v)
}

func checkResume(t *testing.T, s *application.Service, v domain.Snapshot) {
	t.Helper()
	sub, err := s.Watch(t.Context(), "one", 1)
	if err != nil {
		t.Fatal(err)
	}
	event, err := sub.Next(t.Context())
	if err != nil || event.Kind != "snapshot" || event.Snapshot != v {
		t.Fatal("требуется синхронизация по текущему снимку", err)
	}
	replay, err := s.Calculate(t.Context(), application.CalculateBuild{SessionID: "one", RequestID: "calc-7", ExpectedRevision: v.Revision - 1})
	if err != nil || replay != v {
		t.Fatal("изменён ответ на повторную команду", err)
	}
}

func checkUndoBoundary(t *testing.T, s *application.Service, v domain.Snapshot) {
	t.Helper()
	v = move(t, s, v, "undo", "18")
	checkHistory(t, s, "one", 0, 2)
	_, err := s.Apply(t.Context(), application.ApplyBuild{SessionID: "one", RequestID: "too-far", ExpectedRevision: v.Revision, HistoryAction: "undo"})
	if err == nil {
		t.Fatal("доступна третья отмена")
	}
	v = move(t, s, v, "redo", "19")
	v = move(t, s, v, "redo", "20")
	v = move(t, s, v, "undo", "19")
	_, err = s.Rename(t.Context(), application.RenameBuild{SessionID: "one", RequestID: "new", ExpectedRevision: v.Revision, BuildName: "Другая ветка"})
	if err != nil {
		t.Fatal(err)
	}
	checkHistory(t, s, "one", 2, 0)
}

func TestInterruptedMigrationKeepsOriginalJournal(t *testing.T) {
	base := t.TempDir()
	fixture := "../../testdata/compat/0.0.5/sessions.db"
	if _, err := Restore(t.Context(), fixture, base, "upgrade"); err != nil {
		t.Fatal(err)
	}
	j, err := Open(t.Context(), base, "upgrade")
	if err != nil {
		t.Fatal(err)
	}
	defer j.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := j.Migrate(ctx, nil); err == nil {
		t.Fatal("перенос после отмены")
	}
	if err := j.Close(); err != nil {
		t.Fatal(err)
	}
	verifySchema(t, j.Path(), "2")
	next, _ := openService(t, base, "upgrade")
	if err := next.Close(); err != nil {
		t.Fatal(err)
	}
	verifySchema(t, j.Path(), "3")
}

func verifySchema(t *testing.T, path, schema string) {
	t.Helper()
	info, err := Verify(t.Context(), path)
	if err != nil || info.Schema != schema || info.Records == 0 {
		t.Fatalf("проверка формата %s: %+v %v", schema, info, err)
	}
}
