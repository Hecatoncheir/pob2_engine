package engine

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

//go:embed trade_stats.json.gz
var tradeData []byte

type tradeStat struct {
	id, en, ru string
	numeric    bool
}

type tradeIndex struct {
	patterns map[string]string
	entries  []tradeStat
	numeric  map[string]bool
}

var tradeStats = sync.OnceValues(func() (*tradeIndex, error) {
	stream, err := gzip.NewReader(bytes.NewReader(tradeData))
	if err != nil {
		return nil, err
	}
	defer stream.Close()
	var values [][3]string
	if err = json.NewDecoder(stream).Decode(&values); err != nil {
		return nil, err
	}
	index := &tradeIndex{patterns: map[string]string{}, numeric: make(map[string]bool, len(values))}
	for _, v := range values {
		numeric := strings.Contains(v[1], "#")
		index.numeric[v[0]] = numeric
		index.addPattern(v[0], v[1])
		index.addPattern(v[0], v[2])
		index.entries = append(index.entries, tradeStat{v[0], v[1], v[2], numeric})
	}
	return index, nil
})

func tradePage(args row) (row, error) {
	index, err := tradeStats()
	if err != nil {
		return nil, err
	}
	q := strings.ToLower(strings.TrimSpace(str(args, "query")))
	offset, limit := max(0, num(args, "offset")), min(1000, tradePageLimit(num(args, "limit")))
	entries := []row{}
	count := 0
	for _, s := range index.entries {
		if q != "" && !strings.Contains(strings.ToLower(s.en+" "+s.ru+" "+s.id), q) {
			continue
		}
		count++
		if count <= offset || len(entries) >= limit {
			continue
		}
		kind, _, _ := strings.Cut(s.id, ".")
		entries = append(entries, row{"id": s.id, "type": kind, "label": s.ru, "en": s.en, "numeric": s.numeric})
	}
	return row{"source": source, "stats": entries, "offset": offset, "total": count}, nil
}

func tradePageLimit(value int) int {
	if value < 1 {
		return 100
	}
	return value
}

func tradeFilters(filters []any) ([]row, error) {
	if len(filters) > 12 {
		return nil, fmt.Errorf("укажите не более 12 фильтров")
	}
	index, err := tradeStats()
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	result := []row{}
	for _, raw := range filters {
		item, _ := raw.(row)
		id := str(item, "id")
		numeric, ok := index.numeric[id]
		if !ok || seen[id] {
			return nil, fmt.Errorf("неизвестный или повторный фильтр %q", id)
		}
		seen[id] = true
		value, err := tradeBounds(item, numeric)
		if err != nil {
			return nil, fmt.Errorf("фильтр %s — %w", id, err)
		}
		result = append(result, row{"id": id, "value": value})
	}
	return result, nil
}

func tradeBounds(item row, numeric bool) (row, error) {
	if _, ok := item["option"]; ok {
		return nil, fmt.Errorf("варианты для этого свойства не предусмотрены")
	}
	values := row{}
	for _, key := range []string{"min", "max"} {
		raw, exists := item[key]
		if !exists {
			continue
		}
		v, ok := raw.(float64)
		if !numeric || !ok {
			return nil, fmt.Errorf("недопустимая граница %s", key)
		}
		values[key] = v
	}
	if len(values) == 2 && values["min"].(float64) > values["max"].(float64) {
		return nil, fmt.Errorf("минимум больше максимума")
	}
	return values, nil
}
