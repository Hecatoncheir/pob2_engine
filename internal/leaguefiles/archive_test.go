package leaguefiles

import (
	"os"
	"path/filepath"
	"testing"
)

func TestArchiveScope(t *testing.T) {
	parent := t.TempDir()
	a := Archive{Dir: filepath.Join(parent, "archive")}
	list, err := a.List()
	if err != nil || len(list.Files) != 0 {
		t.Fatal(list, err)
	}
	for _, name := range []string{"", "..", "nested/a.json", "../file.json", `..\file.json`, "data.xml", "C:target.json", filepath.Join(parent, "file.json")} {
		if _, err = a.Read(name); err == nil {
			t.Fatal("недопустимое имя для чтения", name)
		}
		if _, err = a.Save(t.Context(), name, nil); err == nil {
			t.Fatal("недопустимое имя для записи", name)
		}
	}
	if _, err = os.Stat(a.Dir); !os.IsNotExist(err) {
		t.Fatal("проверка имени создала папку")
	}
}

func TestArchiveNoOverwrite(t *testing.T) {
	a := Archive{Dir: t.TempDir()}
	p := filepath.Join(a.Dir, "лига.json")
	if err := WritePath(p, []byte("first")); err != nil {
		t.Fatal(err)
	}
	if err := WritePath(p, []byte("second")); err == nil {
		t.Fatal("принята перезапись")
	}
	if raw, err := os.ReadFile(p); err != nil || string(raw) != "first" {
		t.Fatal(err, string(raw))
	}
	if _, err := a.Read("лига.json"); err == nil {
		t.Fatal("принят повреждённый снимок")
	}
	if err := os.Symlink(p, filepath.Join(a.Dir, "link.json")); err == nil {
		if _, err := a.Read("link.json"); err == nil {
			t.Fatal("принята ссылка")
		}
	}
	entries, err := a.List()
	if err != nil || len(entries.Files) != 1 || entries.Files[0] != "лига.json" {
		t.Fatal(entries, err)
	}
}

func TestProfileSelection(t *testing.T) {
	t.Setenv("POB2_LEAGUE_DIR", "")
	t.Setenv("POB2_UI_HOME", "")
	dir := t.TempDir()
	endpoint := filepath.Join(dir, "mcp-editor", "endpoint.json")
	if a := ProfileArchive(endpoint); a.Dir != filepath.Join(dir, "league-snapshots") {
		t.Fatal(a)
	}
	t.Setenv("POB2_UI_HOME", dir)
	if a := ProfileArchive(""); a.Dir != filepath.Join(dir, "league-snapshots") {
		t.Fatal(a)
	}
	t.Setenv("POB2_LEAGUE_DIR", dir)
	if a := ProfileArchive(endpoint); a.Dir != dir {
		t.Fatal(a)
	}
}
