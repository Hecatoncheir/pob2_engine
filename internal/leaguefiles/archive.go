// Package leaguefiles работает с локальными снимками лиг для CLI и MCP.
package leaguefiles

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/league"
	"github.com/Hecatoncheir/pob2_engine/internal/engine"
)

const maxSize = 32 << 20

// Archive открывает только файлы в папке снимков. Имя поступает от MCP,
// путь к самому профилю задаётся при запуске процесса.
type Archive struct{ Dir string }

func ProfileArchive(endpoint string) Archive {
	if dir := os.Getenv("POB2_LEAGUE_DIR"); dir != "" {
		return Archive{dir}
	}
	profile := os.Getenv("POB2_UI_HOME")
	if profile == "" && filepath.Base(filepath.Dir(endpoint)) == "mcp-editor" {
		profile = filepath.Dir(filepath.Dir(endpoint))
	}
	if profile == "" {
		base := dataRoot()
		if base == "" {
			return Archive{}
		}
		profile = filepath.Join(base, "pob2_ui", "v2")
	}
	return Archive{filepath.Join(profile, "league-snapshots")}
}

func dataRoot() string {
	if runtime.GOOS == "windows" {
		return os.Getenv("LOCALAPPDATA")
	}
	if runtime.GOOS == "darwin" {
		root, _ := os.UserConfigDir()
		return root
	}
	if dir := os.Getenv("XDG_DATA_HOME"); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".local", "share")
}

func validName(name string) bool {
	return filepath.IsLocal(name) && !strings.ContainsAny(name, "/\\:\x00") && strings.HasSuffix(name, ".json") && len(name) > 5
}

func (a Archive) root(create bool) (*os.Root, error) {
	if a.Dir == "" {
		return nil, fmt.Errorf("не определена папка снимков")
	}
	if create {
		if err := os.MkdirAll(a.Dir, 0700); err != nil {
			return nil, err
		}
	}
	return os.OpenRoot(a.Dir)
}

type List struct {
	Current     league.Version `json:"current"`
	ArchiveTree string         `json:"archiveTree"`
	Files       []string       `json:"files"`
}

func (a Archive) List() (List, error) {
	result := List{Current: engine.LeagueVersion(), ArchiveTree: Previous, Files: []string{}}
	root, err := a.root(false)
	if errors.Is(err, os.ErrNotExist) {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	defer root.Close()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return result, err
	}
	for _, entry := range entries {
		if entry.Type().IsRegular() && validName(entry.Name()) {
			result.Files = append(result.Files, entry.Name())
		}
	}
	return result, nil
}

func (a Archive) Read(name string) (engine.Baseline, error) {
	if !validName(name) {
		return engine.Baseline{}, fmt.Errorf("укажите имя снимка .json без пути")
	}
	root, err := a.root(false)
	if err != nil {
		return engine.Baseline{}, err
	}
	defer root.Close()
	info, err := root.Lstat(name)
	if err != nil {
		return engine.Baseline{}, err
	}
	if err = checkFile(info); err != nil {
		return engine.Baseline{}, err
	}
	f, err := root.Open(name)
	if err != nil {
		return engine.Baseline{}, err
	}
	return decode(f)
}

func ReadPath(path string) (engine.Baseline, error) {
	if strings.HasPrefix(path, "@") {
		return ProfileArchive("").Read(path[1:])
	}
	info, err := os.Stat(path)
	if err != nil {
		return engine.Baseline{}, err
	}
	if err = checkFile(info); err != nil {
		return engine.Baseline{}, err
	}
	f, err := os.Open(path)
	if err != nil {
		return engine.Baseline{}, err
	}
	return decode(f)
}

func checkFile(info os.FileInfo) error {
	if !info.Mode().IsRegular() || info.Size() > maxSize {
		return fmt.Errorf("требуется обычный файл снимка до 32 МиБ")
	}
	return nil
}

func decode(f *os.File) (engine.Baseline, error) {
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil {
		return engine.Baseline{}, err
	}
	if len(raw) > maxSize {
		return engine.Baseline{}, fmt.Errorf("снимок больше 32 МиБ")
	}
	return engine.ReadLeagueSnapshot(raw)
}

func (a Archive) Save(ctx context.Context, name string, xml []byte) (league.Version, error) {
	if !validName(name) {
		return league.Version{}, fmt.Errorf("укажите имя нового снимка .json без пути")
	}
	root, err := a.root(true)
	if err != nil {
		return league.Version{}, err
	}
	defer root.Close()
	return save(ctx, root, name, xml)
}

func SavePath(ctx context.Context, path string, xml []byte) (league.Version, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return league.Version{}, err
	}
	defer root.Close()
	return save(ctx, root, filepath.Base(path), xml)
}

func save(ctx context.Context, root *os.Root, name string, xml []byte) (league.Version, error) {
	c, err := engine.New()
	if err != nil {
		return league.Version{}, err
	}
	snapshot, err := c.LeagueSnapshot(ctx, xml)
	if err != nil {
		return league.Version{}, err
	}
	data, err := json.Marshal(snapshot)
	if err != nil {
		return league.Version{}, err
	}
	return snapshot.Baseline.Catalog.Version, writeNew(root, name, data)
}

func WritePath(path string, data []byte) error {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer root.Close()
	return writeNew(root, filepath.Base(path), data)
}

func writeNew(root *os.Root, name string, data []byte) error {
	f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if os.IsExist(err) {
		return fmt.Errorf("файл уже существует. Выберите новое имя")
	}
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		_ = root.Remove(name)
	}
	return err
}
