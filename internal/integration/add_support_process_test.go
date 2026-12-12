package integration_test

import (
	"reflect"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/application"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestMissingSupportDoesNotChangeBuild(t *testing.T) {
	s := newGroupScenario(t)
	before := supportSnapshot(t, s)
	_, err := s.client.PreviewSupport(s.ctx, application.PreviewSupport{SessionID: "main", ExpectedRevision: before.Revision, SupportID: "unknown"})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("неизвестный камень принят: %v", err)
	}
	if !reflect.DeepEqual(before, supportSnapshot(t, s)) {
		t.Fatal("предпросмотр изменил сборку")
	}
}

func supportSnapshot(t *testing.T, s *groupScenario) application.SnapshotView {
	t.Helper()
	snapshot, err := s.client.Snapshot(s.ctx, "main")
	if err != nil {
		t.Fatal(err)
	}
	view, err := application.ViewSnapshot(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	return view
}
func checkSupportRetry(t *testing.T, s *groupScenario, command application.ApplyBuild, want application.SnapshotView) {
	t.Helper()
	snapshot, err := s.client.Apply(s.ctx, command)
	if err != nil {
		t.Fatal(err)
	}
	view, err := application.ViewSnapshot(snapshot)
	if err != nil || !reflect.DeepEqual(view, want) {
		t.Fatalf("повтор gRPC вернул другой ответ: %v", err)
	}
}

func checkBuildEditRestart(t *testing.T, s *groupScenario, command application.ApplyBuild, added, updated application.SnapshotView) {
	t.Helper()
	_ = s.mcp.Close()
	_ = s.client.Close()
	if err := s.process.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	<-s.process.done
	s.process = startServer(t, s.ctx, "--profile", "groups", "--runtime-dir", t.TempDir(), "--data-dir", s.dataDir)
	s.connect()
	checkSupportRetry(t, s, command, added)
	if current := supportSnapshot(t, s); !reflect.DeepEqual(current, updated) {
		t.Fatal("перезапуск или повтор изменил сохранённую сборку")
	}
}
