package rules

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/Hecatoncheir/pob2_engine/internal/privatefs"
)

const builtinID = "builtin"

var hashPattern = regexp.MustCompile("^[0-9a-f]{64}$")

type selection struct {
	Current  string `json:"current"`
	Previous string `json:"previous,omitempty"`
}
type Status struct {
	Version string `json:"version"`
	Client  string `json:"client"`
	SHA256  string `json:"sha256"`
	Builtin bool   `json:"builtin"`
	Warning string `json:"warning,omitempty"`
	Restart bool   `json:"restart,omitempty"`
}

var failure atomic.Pointer[string]

func recordFailure(err error) {
	message := "Проблема пакета YAML. " + err.Error()
	failure.CompareAndSwap(nil, &message)
}

func Warning() string {
	if v := failure.Load(); v != nil {
		return *v
	}
	return ""
}

func (p *Package) Status() Status {
	return Status{Version: p.doc.Version, Client: p.doc.Client, SHA256: p.sha, Builtin: p.sha == builtin().sha, Warning: Warning()}
}

func directory() (string, error) {
	if dir := os.Getenv("POB2_RULES_DIR"); dir != "" {
		if !filepath.IsAbs(dir) {
			return "", fmt.Errorf("POB2_RULES_DIR требует абсолютный путь")
		}
		return dir, nil
	}
	root, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "pob2-engine", "rules"), nil
}

func readFile(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(raw)) > limit {
		return nil, fmt.Errorf("превышен размер файла правил")
	}
	return raw, err
}

func selected(dir string) (selection, error) {
	raw, err := readFile(filepath.Join(dir, "selection.json"), 1024)
	if errors.Is(err, os.ErrNotExist) {
		return selection{Current: builtinID}, nil
	}
	if err != nil {
		return selection{}, err
	}
	var s selection
	if json.Unmarshal(raw, &s) != nil || s.Current == "" {
		return s, fmt.Errorf("повреждён выбор пакета")
	}
	return s, nil
}

func readPackage(dir, id string) (*Package, error) {
	if id == builtinID {
		return builtin(), nil
	}
	if !hashPattern.MatchString(id) {
		return nil, fmt.Errorf("неверный идентификатор пакета")
	}
	raw, err := readFile(filepath.Join(dir, id+".yaml"), MaxBytes)
	if err != nil {
		return nil, err
	}
	return candidate(raw, id)
}

func candidate(raw []byte, sha string) (*Package, error) {
	p, err := Load(raw)
	if err != nil {
		return nil, err
	}
	if sha != p.sha {
		return nil, fmt.Errorf("SHA-256 пакета не совпадает")
	}
	if err = p.compatible(builtin()); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *Package) compatible(base *Package) error {
	if p.doc.Client != base.doc.Client {
		return fmt.Errorf("версия клиента %s, нужна %s", p.doc.Client, base.doc.Client)
	}
	// Порядок YAML определяет первую ошибку одинаково в CLI и MCP.
	for _, r := range base.doc.Rules {
		id := r.ID
		c := p.index[id]
		if c == nil || c.Unit != r.Unit || !slices.Equal(c.Inputs, r.Inputs) {
			return fmt.Errorf("нарушен контракт %s", id)
		}
	}
	for _, e := range base.doc.Events {
		if !slices.ContainsFunc(p.doc.Events, func(other Event) bool { return e.Skill == other.Skill }) {
			return fmt.Errorf("отсутствует событие %s", e.Action)
		}
	}
	return p.checkBindings(base)
}

func (p *Package) checkBindings(base *Package) error {
	allowed := map[string]bool{}
	required := map[string]bool{}
	for _, b := range base.doc.Bindings {
		required[b.id()] = true
		for _, stat := range strings.Fields(b.Stat) {
			allowed[stat] = true
		}
	}
	for _, b := range p.doc.Bindings {
		delete(required, b.id())
		for _, stat := range strings.Fields(b.Stat) {
			if !allowed[stat] {
				return fmt.Errorf("неизвестный показатель %s", stat)
			}
		}
	}
	if len(required) != 0 {
		return fmt.Errorf("отсутствуют связи свойств (%d)", len(required))
	}
	return nil
}

// Один процесс использует один неизменяемый набор. Ошибка чтения
// при запуске не уничтожает выбор и не мешает откату из CLI.
func startup() *Package {
	p, err := restore()
	if err != nil {
		recordFailure(fmt.Errorf("используется встроенный комплект. %w", err))
		return builtin()
	}
	return p
}

func restore() (*Package, error) {
	dir, err := directory()
	if err != nil {
		return nil, err
	}
	s, err := selected(dir)
	if err != nil {
		return nil, err
	}
	return readPackage(dir, s.Current)
}

func replaceFile(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".rules-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return privatefs.Replace(f.Name(), path)
}

// Switch меняет только выбор для следующего процесса. Файл YAML и
// указатель публикуются по очереди под общей блокировкой.
func Switch(op string, raw []byte, sha string) (Status, error) {
	dir, err := directory()
	if err != nil {
		return Status{}, err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return Status{}, err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return Status{}, fmt.Errorf("ожидался локальный каталог правил")
	}
	lock, err := privatefs.TryLock(filepath.Join(dir, "lock"))
	if err != nil {
		return Status{}, err
	}
	defer lock.Close()
	old, err := selected(dir)
	if err != nil {
		return Status{}, err
	}
	next, p, err := selectNext(dir, op, old, raw, sha)
	if err != nil {
		return Status{}, err
	}
	if next.Current != old.Current {
		data, err := json.Marshal(next)
		if err != nil {
			return Status{}, err
		}
		if err = replaceFile(filepath.Join(dir, "selection.json"), data); err != nil {
			return Status{}, err
		}
	}
	result := p.Status()
	result.Restart = true
	result.Warning = ""
	return result, nil
}

func selectNext(dir, op string, old selection, raw []byte, sha string) (selection, *Package, error) {
	next := selection{Previous: old.Current}
	switch op {
	case "install":
		p, err := candidate(raw, sha)
		if err != nil {
			return next, nil, err
		}
		next.Current = p.sha
		err = replaceFile(filepath.Join(dir, p.sha+".yaml"), raw)
		return next, p, err
	case "rollback":
		if old.Previous == "" {
			return next, nil, fmt.Errorf("нет предыдущего пакета")
		}
		next.Current = old.Previous
	case "reset":
		next.Current = builtinID
	default:
		return next, nil, fmt.Errorf("неизвестная операция")
	}
	p, err := readPackage(dir, next.Current)
	return next, p, err
}
