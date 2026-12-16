package engine

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
)

func (w *Workbench) tradeCatalog(slot string, args row) (row, error) {
	catalog, err := tradePage(args)
	if err != nil {
		return nil, err
	}
	if num(args, "offset") > 0 {
		return catalog, nil
	}
	if text := str(args, "itemText"); text != "" {
		index, err := tradeStats()
		if err != nil {
			return nil, err
		}
		match := index.suggest(text)
		catalog["itemFilters"], catalog["unmatched"] = match.filters, match.unmatched
	}
	names := []string{}
	for _, it := range w.Items {
		if slices.Contains(it.Slots, slot) {
			names = append(names, it.Name)
		}
	}
	slices.Sort(names)
	catalog["bases"] = slices.Compact(names)
	catalog["currencies"] = []row{{"id": "divine", "label": "Divine Orb"}, {"id": "exalted", "label": "Exalted Orb"}}
	return catalog, nil
}

func (w *Workbench) trade(method string, a row) (row, error) {
	if method == "getTradeCatalog" {
		return w.tradeCatalog(strings.TrimSuffix(str(a, "slot"), " Swap"), a)
	}
	league := strings.TrimSpace(str(a, "league"))
	if league == "" || strings.ContainsAny(league, "/\\") || league == ".." || league == "." {
		return nil, fmt.Errorf("укажите лигу")
	}
	status := "any"
	if a["online"] == true {
		status = "securable"
	}
	q := row{"status": row{"option": status}}
	if base := str(a, "base"); base != "" {
		q["type"] = base
	}
	if price, ok := a["maxPrice"].(float64); ok {
		q["filters"] = row{"trade_filters": row{"filters": row{"price": row{"max": price, "option": str(a, "currency")}}}}
	}
	filters, _ := a["filters"].([]any)
	if len(filters) > 0 {
		stats, err := tradeFilters(filters)
		if err != nil {
			return nil, err
		}
		q["stats"] = []row{{"type": "and", "filters": stats}}
	}
	raw, err := json.Marshal(row{"query": q, "sort": row{"price": "asc"}})
	if err != nil {
		return nil, err
	}
	return row{"source": source, "url": "https://www.pathofexile.com/trade2/search/poe2/" + url.PathEscape(league) + "?q=" + url.QueryEscape(string(raw))}, nil
}
