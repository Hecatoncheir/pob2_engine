package storage

import (
	"path/filepath"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/application"
)

func BenchmarkPublishedCalculationAppend(b *testing.B) {
	base := b.TempDir()
	fixture := filepath.Join("..", "..", "testdata", "compat", "0.0.5", "sessions.db")
	if _, err := Restore(b.Context(), fixture, base, "measured"); err != nil {
		b.Fatal(err)
	}
	journal, err := Open(b.Context(), base, "measured")
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = journal.Close() })
	if _, err := application.OpenService(b.Context(), journal); err != nil {
		b.Fatal(err)
	}
	var sample application.Change
	if err := journal.Load(b.Context(), func(c application.Change) error {
		if c.Result.CalculationJSON != "" {
			sample = c
		}
		return nil
	}); err != nil {
		b.Fatal(err)
	}
	if sample.State == nil {
		b.Fatal("в эталонной базе нет сохранённого расчёта")
	}
	for b.Loop() {
		if err := journal.Append(b.Context(), sample); err != nil {
			b.Fatal(err)
		}
	}
}
