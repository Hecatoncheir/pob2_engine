// Package league сравнивает два локальных снимка по постоянным идентификаторам GGG.
package league

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
)

type Version struct {
	Rules    string `json:"rules,omitempty"`
	League   string `json:"league"`
	Tree     string `json:"tree"`
	Client   string `json:"client,omitempty"`
	Revision string `json:"revision,omitempty"`
}

// Номер позиции нужен для XML. Перенос выполняется по ключу карты, то есть ID GGG.
type Entry struct {
	Parameters string `json:"parameters,omitempty"`

	// Справочные строки для отчёта. Изменение оформления само по себе не меняет свойства.
	Details     []string       `json:"details,omitempty"`
	Format      int            `json:"format,omitempty"`
	Name        string         `json:"name"`
	Index       int            `json:"index,omitempty"`
	Kind        string         `json:"kind,omitempty"`
	Effects     string         `json:"effects"`
	Links       string         `json:"links,omitempty"`
	Parts       map[int]string `json:"parts,omitempty"`
	Description []string       `json:"description,omitempty"`
	Levels      []int          `json:"levels,omitempty"`
}

type Entries map[string]Entry
type Catalog struct {
	Version      Version `json:"version"`
	Nodes        Entries `json:"nodes"`
	Classes      Entries `json:"classes"`
	Ascendancies Entries `json:"ascendancies"`
	Overrides    Entries `json:"overrides"`
	Gems         Entries `json:"gems,omitempty"`
	Items        Entries `json:"items,omitempty"`
	Rules        Entries `json:"rules,omitempty"`
}

func Hash(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	} // Только структуры снимка без произвольных значений.
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func (c Catalog) Positions() (map[int]string, error) {
	ids := make(map[int]string, len(c.Nodes))
	for id, n := range c.Nodes {
		if id == "" || n.Index <= 0 || n.Index > 1000000 || ids[n.Index] != "" {
			return nil, fmt.Errorf("неверная или неоднозначная позиция дерева %d", n.Index)
		}
		ids[n.Index] = id
	}
	return ids, nil
}

type Change struct {
	Kind   string   `json:"kind"`
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Fields []string `json:"fields"`
	Before []string `json:"before,omitempty"`
	After  []string `json:"after,omitempty"`
}
type Diff struct {
	Added   int      `json:"added"`
	Removed int      `json:"removed"`
	Changed int      `json:"changed"`
	Entries []Change `json:"entries,omitempty"`
}

// Для правил с отдельным отпечатком параметров изменение номера сборки
// клиента или оформления файла не считается изменением механики.
func effectsChanged(a, b Entry) bool {
	if a.Parameters != "" && b.Parameters != "" {
		return a.Parameters != b.Parameters
	}
	return a.Effects != b.Effects
}

func differences(a, b Entry) []string {
	var fields []string
	if a.Name != b.Name {
		fields = append(fields, "название")
	}
	if a.Index != b.Index {
		fields = append(fields, "номер")
	}
	if a.Kind != b.Kind {
		fields = append(fields, "тип")
	}
	if effectsChanged(a, b) || !slices.Equal(a.Description, b.Description) {
		fields = append(fields, "свойства")
	}
	if a.Links != b.Links {
		fields = append(fields, "связи")
	}
	if !maps.Equal(a.Parts, b.Parts) {
		fields = append(fields, "варианты")
	}
	if !slices.Equal(a.Levels, b.Levels) {
		fields = append(fields, "уровни")
	}
	return fields
}

func compare(before, after Entries) Diff {
	var d Diff
	for _, id := range slices.Sorted(maps.Keys(before)) {
		a := before[id]
		b, ok := after[id]
		if !ok {
			d.add(Change{Kind: "removed", ID: id, Name: a.Name, Fields: []string{"удалено"}, Before: slices.Concat(a.Description, a.Details)})
			continue
		}
		if fields := differences(a, b); len(fields) > 0 {
			d.add(change(id, a, b, fields))
		}
	}
	for _, id := range slices.Sorted(maps.Keys(after)) {
		if _, ok := before[id]; !ok {
			d.add(Change{Kind: "added", ID: id, Name: after[id].Name, Fields: []string{"добавлено"}, After: slices.Concat(after[id].Description, after[id].Details)})
		}
	}
	return d
}

func (d *Diff) add(c Change) {
	d.count(c.Kind)
	d.Entries = append(d.Entries, c)
}

func Compare(a, b Catalog) map[string]Diff {
	out := map[string]Diff{"nodes": compare(a.Nodes, b.Nodes), "classes": compare(a.Classes, b.Classes),
		"ascendancies": compare(a.Ascendancies, b.Ascendancies), "overrides": compare(a.Overrides, b.Overrides)}
	// Не выдаём отсутствие исторической таблицы за массовое добавление записей.
	if a.Version.Client != "" && b.Version.Client != "" {
		out["gems"] = compare(a.Gems, b.Gems)
		out["items"] = compare(a.Items, b.Items)
		out["rules"] = compare(a.Rules, b.Rules)
	}
	return out
}

func change(id string, a, b Entry, fields []string) Change {
	out := Change{Kind: "changed", ID: id, Name: b.Name, Fields: fields}
	if a.Name != b.Name {
		out.Before = append(out.Before, a.Name)
		out.After = append(out.After, b.Name)
	}
	if a.Index != b.Index {
		out.Before = append(out.Before, fmt.Sprint(a.Index))
		out.After = append(out.After, fmt.Sprint(b.Index))
	}
	if a.Kind != b.Kind {
		out.Before = append(out.Before, a.Kind)
		out.After = append(out.After, b.Kind)
	}
	if !slices.Equal(a.Levels, b.Levels) {
		out.Before = append(out.Before, fmt.Sprint("Уровни ", a.Levels))
		out.After = append(out.After, fmt.Sprint("Уровни ", b.Levels))
	}
	if !maps.Equal(a.Parts, b.Parts) {
		out.Before = append(out.Before, partNames(a.Parts)...)
		out.After = append(out.After, partNames(b.Parts)...)
	}
	if !slices.Equal(a.Description, b.Description) {
		out.Before = append(out.Before, a.Description...)
		out.After = append(out.After, b.Description...)
	}
	if effectsChanged(a, b) || a.Links != b.Links {
		out.Before = append(out.Before, a.Details...)
		out.After = append(out.After, b.Details...)
	}
	return out
}

func partNames(parts map[int]string) []string {
	var names []string
	for _, i := range slices.Sorted(maps.Keys(parts)) {
		names = append(names, fmt.Sprintf("Вариант %d — %s", i, parts[i]))
	}
	return names
}
