package marketprices

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Hecatoncheir/pob2_engine/internal/buildinfo"
)

const maxBytes = 12 << 20

type response struct {
	body      []byte
	header    http.Header
	unchanged bool
}

func (c client) get(ctx context.Context, address, tag string) (response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return response{}, fmt.Errorf("некорректный адрес сводки")
	}
	req.Header.Set("User-Agent", "PoB-II/"+buildinfo.Version+" (contact: https://github.com/Hecatoncheir/pob2_ui/issues)")
	req.Header.Set("Accept", "application/json")
	if tag != "" {
		req.Header.Set("If-None-Match", tag)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return response{}, fmt.Errorf("не удалось подключиться к источнику цен")
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusNotModified:
		if tag != "" {
			return response{unchanged: true, header: res.Header}, nil
		}
		return response{}, fmt.Errorf("получен пустой ответ")
	case http.StatusTooManyRequests:
		return response{}, retryError{wait: retryAfter(res.Header, c.now())}
	default:
		return response{}, fmt.Errorf("источник цен вернул HTTP %d", res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxBytes+1))
	if err != nil || len(raw) > maxBytes {
		return response{}, fmt.Errorf("не удалось прочитать сводку цен")
	}
	return response{body: raw, header: res.Header}, nil
}

type ninjaReply struct {
	Core  struct{ Primary string }
	Lines []struct {
		Name, BaseType, Variant string
		Corrupted               *bool
		ListingCount            *int
		PrimaryValue            float64
	}
}

func (c client) ninja(ctx context.Context, q Request, old snapshot) (snapshot, error) {
	u := url.URL{Scheme: "https", Host: "poe.ninja", Path: "/poe2/api/economy/stash/current/item/overview"}
	u.RawQuery = url.Values{"league": {q.League}, "type": {ninjaTypes[q.Category]}}.Encode()
	res, err := c.get(ctx, u.String(), old.ETag)
	if err != nil {
		return snapshot{}, err
	}
	if !res.unchanged {
		old.Prices, err = decodeNinja(res.body)
		if err != nil {
			return snapshot{}, err
		}
		old.ETag = res.header.Get("ETag")
	}
	old.Storable = cacheable(res.header)
	old.TTL = ttl(res.header)
	return old, nil
}

func decodeNinja(data []byte) ([]Quote, error) {
	var d ninjaReply
	if json.Unmarshal(data, &d) != nil || d.Lines == nil || d.Core.Primary == "" {
		return nil, fmt.Errorf("неизвестный формат poe.ninja")
	}
	rows := []Quote{}
	for _, line := range d.Lines {
		if line.Name == "" || line.BaseType == "" || line.PrimaryValue <= 0 {
			continue
		}
		rows = append(rows, Quote{"ninja", line.Name, line.BaseType, line.Variant, line.Corrupted, line.PrimaryValue, d.Core.Primary, line.ListingCount})
	}
	if len(rows) == 0 && len(d.Lines) > 0 {
		return nil, fmt.Errorf("в ответе poe.ninja нет распознанных цен")
	}
	return rows, nil
}

type scoutReply struct {
	CurrentPage, Pages, Total int
	Items                     []struct {
		Name, Type, CategoryApiId string
		CurrentPrice              float64
		CurrentQuantity           *int
	}
}

func scoutAddress(q Request, page int) string {
	u := url.URL{Scheme: "https", Host: "api.poe2scout.com", Path: "/poe2/Leagues/" + q.League + "/Uniques/ByCategory"}
	u.RawQuery = url.Values{"category": {q.Category}, "referenceCurrency": {"divine"}, "perPage": {"35"}, "page": {strconv.Itoa(page)}, "dataPoints": {"7"}}.Encode()
	return u.String()
}

func decodeScout(data []byte, category string, page int) (scoutReply, error) {
	var d scoutReply
	if json.Unmarshal(data, &d) != nil || d.Items == nil || d.CurrentPage != page || d.Pages > 24 || d.Pages < 0 {
		return scoutReply{}, fmt.Errorf("неизвестный формат POE2 Scout")
	}
	for _, line := range d.Items {
		if line.CategoryApiId != "" && line.CategoryApiId != category {
			return scoutReply{}, fmt.Errorf("POE2 Scout вернул другую категорию")
		}
	}
	return d, nil
}

func (d scoutReply) prices() []Quote {
	rows := []Quote{}
	for _, line := range d.Items {
		if line.Name == "" || line.Type == "" || line.CurrentPrice <= 0 {
			continue
		}
		rows = append(rows, Quote{"scout", line.Name, line.Type, "", nil, line.CurrentPrice, "divine", line.CurrentQuantity})
	}
	return rows
}

func (c client) scout(ctx context.Context, q Request) (snapshot, error) {
	out := snapshot{Prices: []Quote{}, Storable: true}
	pages, total, count := 1, 0, 0
	for page := 1; page <= pages; page++ {
		res, err := c.get(ctx, scoutAddress(q, page), "")
		if err != nil {
			return snapshot{}, err
		}
		d, err := decodeScout(res.body, q.Category, page)
		if err != nil {
			return snapshot{}, err
		}
		if page == 1 {
			pages, total = d.Pages, d.Total
		}
		if pages != d.Pages || total != d.Total {
			return snapshot{}, fmt.Errorf("состав сводки изменился при загрузке")
		}
		count += len(d.Items)
		out.Prices = append(out.Prices, d.prices()...)
		out.Storable = out.Storable && cacheable(res.header)
		out.TTL = max(out.TTL, ttl(res.header))
	}
	if count != total {
		return snapshot{}, fmt.Errorf("неполная сводка POE2 Scout")
	}
	return out, nil
}

func cacheable(h http.Header) bool {
	return !strings.Contains(strings.ToLower(h.Get("Cache-Control")), "no-store")
}

func ttl(h http.Header) time.Duration {
	duration := 15 * time.Minute
	for directive := range strings.SplitSeq(h.Get("Cache-Control"), ",") {
		key, value, _ := strings.Cut(strings.ToLower(strings.TrimSpace(directive)), "=")
		if key == "no-cache" {
			return 0
		}
		if key == "max-age" {
			duration = max(duration, seconds(value))
		}
	}
	return duration
}

func seconds(s string) time.Duration {
	n, _ := strconv.Atoi(strings.Trim(s, "\""))
	return time.Duration(min(86400*30, max(n, 0))) * time.Second
}

func retryAfter(h http.Header, now time.Time) time.Duration {
	v := h.Get("Retry-After")
	if date, err := http.ParseTime(v); err == nil {
		return max(time.Minute, date.Sub(now))
	}
	return max(time.Minute, seconds(v))
}

type retryError struct{ wait time.Duration }

func (e retryError) Error() string {
	return "Лимит запросов. Повторите позже."
}
