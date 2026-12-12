package application

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestBuildHistoryRecoversNotesAndRename(t *testing.T) {
	ctx := t.Context()
	storage := &testJournal{}
	service, err := OpenServiceWithCalculator(ctx, storage, testCalculator(t))
	if err != nil {
		t.Fatal(err)
	}
	xml, err := os.ReadFile("../../testdata/reference/fireball.xml")
	if err != nil {
		t.Fatal(err)
	}
	start, err := service.Create(ctx, CreateSession{SessionID: "notes", BuildName: "Сборка", RequestID: "create", XML: string(xml)})
	if err != nil {
		t.Fatal(err)
	}
	note, err := service.Apply(ctx, ApplyBuild{SessionID: "notes", ExpectedRevision: 1, RequestID: "notes",
		Edit: &build.Edit{Notes: &build.NotesEdit{Text: "План & условия <теста>\r\nШаг 1"}}})
	if err != nil || !strings.Contains(note.BuildXML, "План &amp; условия &lt;теста&gt;") {
		t.Fatalf("заметки не сохранились: %v", err)
	}
	checkHistoryRename(t, service, storage, start.BuildXML, note.BuildXML)
}

func checkHistoryRename(t *testing.T, service *Service, storage *testJournal, initialXML, noteXML string) {
	t.Helper()
	ctx := t.Context()
	rename := RenameBuild{SessionID: "notes", ExpectedRevision: 2, RequestID: "rename", BuildName: "Новая"}
	if _, err := service.Rename(ctx, rename); err != nil {
		t.Fatal(err)
	}
	undo := ApplyBuild{SessionID: "notes", ExpectedRevision: 3, RequestID: "undo-name", HistoryAction: "undo"}
	storage.writeError = errors.New("запись недоступна")
	_, err := service.Apply(ctx, undo)
	expectCode(t, err, StorageFailure)
	storage.writeError = nil
	if result, err := service.Apply(ctx, undo); err != nil || result.BuildName != "Сборка" || result.BuildXML != noteXML {
		t.Fatalf("отмена имени: %v", err)
	}
	restored, err := OpenServiceWithCalculator(ctx, storage, testCalculator(t))
	if err != nil {
		t.Fatal(err)
	}
	checkRecoveredHistory(t, restored, undo, initialXML, noteXML)
}

func checkRecoveredHistory(t *testing.T, service *Service, replay ApplyBuild, initialXML, noteXML string) {
	t.Helper()
	ctx := t.Context()
	history, err := service.History(ctx, "notes")
	if err != nil || history != (BuildHistory{Revision: 4, Undo: 1, Redo: 1}) {
		t.Fatalf("потеря истории: %v, %v", history, err)
	}
	if result, err := service.Apply(ctx, replay); err != nil || result.Revision != 4 {
		t.Fatalf("повтор команды истории: %v", err)
	}
	undo := ApplyBuild{SessionID: "notes", ExpectedRevision: 4, RequestID: "undo-notes", HistoryAction: "undo"}
	if result, err := service.Apply(ctx, undo); err != nil || result.BuildXML != initialXML {
		t.Fatalf("отмена заметок: %v", err)
	}
	redo := ApplyBuild{SessionID: "notes", ExpectedRevision: 5, RequestID: "redo-notes", HistoryAction: "redo"}
	if result, err := service.Apply(ctx, redo); err != nil || result.BuildXML != noteXML {
		t.Fatalf("повтор заметок: %v", err)
	}
}
