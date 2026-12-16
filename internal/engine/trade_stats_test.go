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

func TestTradeItemStats(t *testing.T) {
	w := newSession(t)
	input := "Rarity: RARE\nЗимний сумрак\nПлащ пройдохи\n+86 to maximum Life\n+27% to Fire Resistance\n+27% to Lightning Resistance\n53% increased Evasion Rating and Energy Shield"
	page, err := w.trade("getTradeCatalog", row{"slot": "Body Armour", "itemText": input, "limit": 1})
	if err != nil {
		t.Fatal(err)
	}
	filters := page["itemFilters"].([]row)
	if len(filters) != 4 || len(page["unmatched"].([]string)) > 0 {
		t.Fatal(filters, page["unmatched"])
	}
	for i, id := range []string{"3299347043", "3372524247", "1671376347", "1999113824"} {
		if filters[i]["id"] != "explicit.stat_"+id || filters[i]["min"] != []float64{86, 27, 27, 53}[i] {
			t.Fatal(filters)
		}
	}
	index, _ := tradeStats()
	data := index.suggest("Редкость: Редкий\n+86 к максимуму здоровья\n+27% к сопротивлению огню\n+27% к сопротивлению молнии\n53% повышение уклонения и энергетического щита\n+32 неизвестное свойство")
	if len(data.filters) != 4 || len(data.unmatched) != 1 {
		t.Fatal(data.filters, data.unmatched)
	}
	for i, v := range data.filters {
		if v["id"] != filters[i]["id"] || v["min"] != filters[i]["min"] {
			t.Fatal(v, filters[i])
		}
	}
}

func TestTradeItemRejectsAmbiguousStats(t *testing.T) {
	index := tradeIndex{numeric: map[string]bool{"implicit.life": true}, patterns: map[string]string{}}
	index.addPattern("explicit.one", "# to maximum Life")
	index.addPattern("explicit.two", "# to maximum Life")
	index.addPattern("implicit.life", "# to maximum Life")
	data := index.suggest("Implicits: 1\n{range:0.1}+9 to maximum Life\n+80 to maximum Life\n+30 to maximum Life (implicit)")
	if len(data.filters) != 1 || data.filters[0]["id"] != "implicit.life" || data.filters[0]["min"] != 9.0 || len(data.unmatched) != 2 {
		t.Fatal(data.filters, data.unmatched)
	}
}
