package league

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Query применяется после проверки всей сборки. Фильтры не скрывают конфликты переноса.
type Query struct {
	Category string `json:"category,omitempty" jsonschema:"Раздел nodes / classes / ascendancies / overrides / gems / items / rules"`
	Kind     string `json:"kind,omitempty" jsonschema:"Вид изменения added / removed / changed"`
	Text     string `json:"query,omitempty" jsonschema:"Часть ID GGG или названия либо текст свойства"`
	Summary  bool   `json:"summary,omitempty" jsonschema:"Вернуть только счётчики"`
	Offset   int    `json:"offset,omitempty" jsonschema:"Пропустить столько совпадений"`
	Limit    int    `json:"limit,omitempty" jsonschema:"Размер страницы от 1 до 100"`
}

type Page struct {
	Matched    int `json:"matched"`
	Offset     int `json:"offset"`
	Returned   int `json:"returned"`
	NextOffset int `json:"nextOffset,omitempty"`
}

func (q Query) validate(diffs map[string]Diff) error {
	if _, ok := diffs[q.Category]; q.Category != "" && !ok {
		return fmt.Errorf("раздел %q отсутствует в сравнении", q.Category)
	}
	switch q.Kind {
	case "", "added", "removed", "changed":
	default:
		return fmt.Errorf("ожидается added, removed или changed")
	}
	if q.Offset < 0 || q.Limit < 0 || q.Limit > 100 {
		return fmt.Errorf("укажите неотрицательное смещение и размер страницы до 100")
	}
	if q.Summary && (q.Offset != 0 || q.Limit != 0) {
		return fmt.Errorf("для сводки не нужны параметры страницы")
	}
	return nil
}

// Сначала считаем все совпадения. Страница единая для всех разделов, порядок устойчив.
func (q Query) Select(diffs map[string]Diff) (map[string]Diff, Page, error) {
	page := Page{Offset: q.Offset}
	if err := q.validate(diffs); err != nil {
		return nil, page, err
	}
	q.Text = strings.ToLower(strings.TrimSpace(q.Text))
	out := map[string]Diff{}
	for _, name := range slices.Sorted(maps.Keys(diffs)) {
		if q.Category == "" || q.Category == name {
			out[name] = q.section(diffs[name], &page)
		}
	}
	if !q.Summary && page.Matched > page.Offset+page.Returned {
		page.NextOffset = page.Offset + page.Returned
	}
	return out, page, nil
}

func (q Query) section(source Diff, page *Page) Diff {
	var d Diff
	for _, entry := range source.Entries {
		if !q.matches(entry) {
			continue
		}
		d.count(entry.Kind)
		page.Matched++
		if q.Summary || page.Matched <= q.Offset || (q.Limit != 0 && page.Returned >= q.Limit) {
			continue
		}
		d.Entries = append(d.Entries, entry)
		page.Returned++
	}
	return d
}

func (q Query) matches(v Change) bool {
	if q.Kind != "" && v.Kind != q.Kind {
		return false
	}
	if q.Text == "" {
		return true
	}
	contains := func(s string) bool { return strings.Contains(strings.ToLower(s), q.Text) }
	return contains(v.ID) || contains(v.Name) || slices.ContainsFunc(v.Before, contains) || slices.ContainsFunc(v.After, contains)
}

func (d *Diff) count(kind string) {
	switch kind {
	case "added":
		d.Added++
	case "removed":
		d.Removed++
	case "changed":
		d.Changed++
	}
}
