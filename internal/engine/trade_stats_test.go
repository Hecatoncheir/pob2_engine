package engine

import (
	"encoding/json"
	"net/url"
	"testing"
)

func TestTradeCatalogAndSearch(t *testing.T) {
	w := newSession(t)
	page, err := w.trade("getTradeCatalog", row{"slot": "Helmet", "limit": 1})
	if err != nil || page["total"] != 9256 || len(page["stats"].([]row)) != 1 {
		t.Fatal(err, page["total"])
	}
	id := "explicit.stat_1050105434"
	page, err = tradePage(row{"query": id})
	if err != nil || page["total"] != 1 || page["stats"].([]row)[0]["numeric"] != true {
		t.Fatal(err, page)
	}
	result, err := w.trade("buildTradeSearch", row{"league": "Conquerors of Wraeclast", "maxPrice": 5.0, "currency": "divine", "filters": []any{row{"id": id, "min": 0.0, "max": 100.0}}})
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(str(result, "url"))
	if err != nil || u.Host != "www.pathofexile.com" {
		t.Fatal(result)
	}
	var request struct {
		Query struct {
			Filters row
			Stats   []struct {
				Type    string
				Filters []struct {
					ID    string
					Value row
				}
			}
		}
	}
	if err = json.Unmarshal([]byte(u.Query().Get("q")), &request); err != nil {
		t.Fatal(err)
	}
	q := request.Query
	if len(q.Filters) == 0 || len(q.Stats) != 1 || q.Stats[0].Type != "and" || len(q.Stats[0].Filters) != 1 {
		t.Fatal(q)
	}
	f := q.Stats[0].Filters[0]
	if f.ID != id || f.Value["min"] != 0.0 || f.Value["max"] != 100.0 {
		t.Fatal(f)
	}
	for _, bad := range [][]any{{row{"id": "invalid"}}, {row{"id": id}, row{"id": id}}, {row{"id": id, "min": 3.0, "max": 1.0}}, {row{"id": id, "option": "abc"}}} {
		if _, err := tradeFilters(bad); err == nil {
			t.Fatal(bad)
		}
	}
}
