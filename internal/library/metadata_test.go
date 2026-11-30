package library

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestExistingMetadataAndWriteConflict(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, filename)
	const original = `{"directory":"/builds","active":"Проверка.xml","leagues":{"Проверка.xml":"Forbidden Rites"}}`
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	first, err := Read(root)
	if err != nil || first.Revision == "" {
		t.Fatalf("прежний профиль не прочитан: %v", err)
	}
	const changed = `{"directory":"/builds","active":"Копия.xml","appearances":{}}`
	second, err := Write(t.Context(), root, first.Revision, []byte(changed))
	if err != nil || first.Revision == second.Revision {
		t.Fatalf("изменение не сохранено: %v", err)
	}
	if _, err := Write(t.Context(), root, first.Revision, []byte(original)); !errors.Is(err, ErrRevision) {
		t.Fatalf("устаревшая запись принята: %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if backup, err := Read(root); err != nil || backup.Revision != first.Revision {
		t.Fatalf("не восстановлена предыдущая запись: %v", err)
	}
}
