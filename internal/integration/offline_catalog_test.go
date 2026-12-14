package integration_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Повреждённый или явно заданный отсутствующий пакет должен остановить
// запуск до вывода JSON готовности. Без явного пути доступен встроенный расчёт.
func TestBadCatalogBeforeReady(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	root := t.TempDir()
	input, err := filepath.Abs("../../testdata/native/sessions/fireball.xml")
	if err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(root, "client-data.json")
	if err = os.WriteFile(bad, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{bad, filepath.Join(root, "missing.json")} {
		for _, args := range [][]string{{"calculate", "--file", input}, {"workbench"}, {"workbench", "--grpc"}} {
			cmd := exec.CommandContext(ctx, binary, args...)
			cmd.Dir = root
			cmd.Env = append(cleanCalculationEnvironment(root), "POB2_GAME_DATA="+path)
			var diagnostics bytes.Buffer
			cmd.Stderr = &diagnostics
			out, err := cmd.Output()
			if err == nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 || len(out) != 0 || !bytes.Contains(diagnostics.Bytes(), []byte("client-data.json")) {
				t.Fatalf("%v, %s. Выход %v, байт в stdout %d, диагностика %s", args, path, err, len(out), diagnostics.String())
			}
		}
	}
}
