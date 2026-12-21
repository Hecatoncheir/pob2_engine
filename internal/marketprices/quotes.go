// Package marketprices читает публичные экономические сводки отдельно от расчётов сборки.
package marketprices

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
)

type Request struct {
	League   string
	Category string
	Source   string
	Query    string
	Base     string
	Refresh  bool
	Limit    int
	Offset   int
}

var ninjaTypes = map[string]string{
	"armour": "UniqueArmours", "weapon": "UniqueWeapons", "accessory": "UniqueAccessories",
	"jewel": "UniqueJewels", "flask": "UniqueFlasks", "charm": "UniqueCharms", "sanctum": "UniqueSanctumRelics",
	"tablet": "UniqueTablets",
}

type Quote struct {
	Source    string  `json:"source"`
	Name      string  `json:"name"`
	Base      string  `json:"base"`
	Variant   string  `json:"variant,omitempty"`
	Corrupted *bool   `json:"corrupted,omitempty"`
	Price     float64 `json:"price"`
	Currency  string  `json:"currency"`
	Listings  *int    `json:"listings,omitempty"`
}
type Feed struct {
	Source    string `json:"source"`
	Status    string `json:"status"`
	CheckedAt string `json:"checkedAt,omitempty"`
	NextCheck string `json:"nextCheck,omitempty"`
	Warning   string `json:"warning,omitempty"`
}
type Report struct {
	League   string  `json:"league"`
	Category string  `json:"category"`
	Feeds    []Feed  `json:"feeds"`
	Quotes   []Quote `json:"quotes"`
	Total    int     `json:"total"`
	Offset   int     `json:"offset"`
}

func Lookup(ctx context.Context, args map[string]any) (Report, error) {
	var q Request
	data, err := json.Marshal(args)
	if err != nil {
		return Report{}, err
	}
	if err = json.Unmarshal(data, &q); err != nil {
		return Report{}, err
	}
	return defaultClient().lookup(ctx, q)
}

func (q Request) sources() ([]string, error) {
	var supported []string
	if ninjaTypes[q.Category] != "" {
		supported = append(supported, "ninja")
	}
	if q.Category == "map" || (ninjaTypes[q.Category] != "" && q.Category != "charm" && q.Category != "tablet") {
		supported = append(supported, "scout")
	}
	if len(supported) == 0 {
		return nil, fmt.Errorf("неизвестная категория цен")
	}
	if q.Source == "" || q.Source == "both" {
		return supported, nil
	}
	if !slices.Contains(supported, q.Source) {
		return nil, fmt.Errorf("источник не поддерживает эту категорию")
	}
	return []string{q.Source}, nil
}

func (c client) lookup(ctx context.Context, q Request) (Report, error) {
	q.League = strings.TrimSpace(q.League)
	if q.League == "" || strings.ContainsAny(q.League, "/\\\r\n") || q.League == "." || q.League == ".." {
		return Report{}, fmt.Errorf("проверьте название лиги")
	}
	sources, err := q.sources()
	if err != nil {
		return Report{}, err
	}
	result := Report{League: q.League, Category: q.Category, Quotes: []Quote{}}
	ctx, cancel := context.WithTimeout(ctx, 32*time.Second)
	defer cancel()
	type response struct {
		feed   Feed
		prices []Quote
	}
	responses := make(chan response, len(sources))
	for _, source := range sources {
		go func() { feed, rows := c.read(ctx, source, q); responses <- response{feed, rows} }()
	}
	for range sources {
		part := <-responses
		result.Feeds = append(result.Feeds, part.feed)
		for _, row := range part.prices {
			if q.match(row) {
				result.Quotes = append(result.Quotes, row)
			}
		}
	}
	slices.SortFunc(result.Feeds, func(a, b Feed) int { return strings.Compare(a.Source, b.Source) })
	result.page(q)
	return result, nil
}

func (q Request) match(row Quote) bool {
	if q.Base != "" && !strings.EqualFold(row.Base, strings.TrimSpace(q.Base)) {
		return false
	}
	needle := strings.ToLower(strings.TrimSpace(q.Query))
	return strings.Contains(strings.ToLower(row.Name+" "+row.Base+" "+row.Variant), needle)
}

func (r *Report) page(q Request) {
	slices.SortStableFunc(r.Quotes, func(a, b Quote) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.Base, b.Base), strings.Compare(a.Variant, b.Variant), strings.Compare(a.Source, b.Source), cmp.Compare(a.Price, b.Price))
	})
	r.Total = len(r.Quotes)
	r.Offset = min(r.Total, max(0, q.Offset))
	if q.Limit <= 0 {
		q.Limit = 40
	}
	r.Quotes = r.Quotes[r.Offset:min(r.Total, r.Offset+min(2000, q.Limit))]
}
