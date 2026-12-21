package marketprices

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/Hecatoncheir/pob2_engine/internal/privatefs"
)

type client struct {
	http *http.Client
	root string
	now  func() time.Time
}

func defaultClient() client {
	root := os.Getenv("POB2_ENGINE_LIBRARY_DIR")
	if root == "" {
		root = os.Getenv("POB2_UI_HOME")
	}
	if root == "" {
		if dir, err := os.UserCacheDir(); err == nil {
			root = filepath.Join(dir, "pob2-engine")
		}
	}
	if root != "" {
		root = filepath.Join(root, "market-prices")
	}
	// На некоторых прокси повторный запрос страницы Scout на том же соединении зависает.
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DisableKeepAlives = true
	h := &http.Client{Transport: transport, Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return client{h, root, time.Now}
}

type snapshot struct {
	Prices   []Quote
	Checked  time.Time
	TTL      time.Duration
	ETag     string
	Storable bool
}

func (c client) path(source string, q Request) string {
	league := sha256.Sum256([]byte(q.League))
	return filepath.Join(c.root, fmt.Sprintf("%s-%s-%x.json", source, q.Category, league[:16]))
}

func load(path string) snapshot {
	info, err := os.Stat(path)
	if err != nil || info.Size() > maxBytes {
		return snapshot{}
	}
	data, err := os.ReadFile(path)
	var saved snapshot
	if err != nil || json.Unmarshal(data, &saved) != nil || saved.Prices == nil {
		return snapshot{}
	}
	return saved
}

func save(path string, data any) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".quotes-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(data)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), path)
}

func (s snapshot) feed(source, status string, now time.Time) Feed {
	f := Feed{Source: source, Status: status}
	if s.Checked.IsZero() {
		f.Status = "missing"
		return f
	}
	next := s.Checked.Add(s.TTL)
	if status == "cached" && !now.Before(next) {
		f.Status = "stale"
	}
	f.CheckedAt = s.Checked.UTC().Format(time.RFC3339)
	f.NextCheck = next.UTC().Format(time.RFC3339)
	return f
}

func (c client) read(ctx context.Context, source string, q Request) (Feed, []Quote) {
	if c.root == "" {
		return Feed{Source: source, Status: "missing", Warning: "Нет каталога для кэша цен."}, nil
	}
	path := c.path(source, q)
	old := load(path)
	if !q.Refresh || c.now().Before(old.Checked.Add(old.TTL)) {
		return old.feed(source, "cached", c.now()), old.Prices
	}
	latest, err := c.refresh(ctx, path, source, q, old)
	if err != nil {
		f := old.feed(source, "stale", c.now())
		f.Warning = err.Error()
		if limit, ok := err.(retryError); ok {
			f.NextCheck = c.now().Add(limit.wait).UTC().Format(time.RFC3339)
		}
		return f, old.Prices
	}
	f := latest.feed(source, "updated", c.now())
	if !latest.Storable {
		f.Warning = "Эта сводка доступна только до закрытия страницы."
	}
	return f, latest.Prices
}

func (c client) refresh(ctx context.Context, path, source string, q Request, old snapshot) (snapshot, error) {
	if os.MkdirAll(c.root, 0700) != nil {
		return snapshot{}, fmt.Errorf("не удалось открыть кэш цен")
	}
	lock, err := privatefs.TryLock(filepath.Join(c.root, source+".lock"))
	if err != nil {
		return snapshot{}, fmt.Errorf("другой запрос уже обновляет цены")
	}
	defer lock.Close()
	cooldown := filepath.Join(c.root, source+".retry")
	if wait := c.wait(cooldown); wait > 0 {
		return snapshot{}, retryError{wait}
	}
	var latest snapshot
	if source == "scout" {
		latest, err = c.scout(ctx, q)
	} else {
		latest, err = c.ninja(ctx, q, old)
	}
	if err != nil {
		if limit, ok := err.(retryError); ok {
			_ = save(cooldown, c.now().Add(limit.wait))
		}
		return snapshot{}, err
	}
	latest.Checked = c.now().UTC()
	if !latest.Storable {
		_ = os.Remove(path)
		return latest, nil
	}
	if save(path, latest) != nil {
		return snapshot{}, fmt.Errorf("не удалось сохранить сводку цен")
	}
	return latest, nil
}

func (c client) wait(path string) time.Duration {
	var until time.Time
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &until) != nil {
		return 0
	}
	return until.Sub(c.now())
}
