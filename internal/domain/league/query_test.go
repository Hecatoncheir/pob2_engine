package league

import (
	"slices"
	"testing"
)

func testChanges() map[string]Diff {
	before := Entries{"x": {Name: "Старый", Effects: "1", Description: []string{"Мана 10"}}, "y": {Name: "Утрачен"}}
	after := Entries{"x": {Name: "Новый", Effects: "2", Description: []string{"Мана 15"}}, "z": {Name: "Добавлен"}}
	return map[string]Diff{"nodes": compare(before, after), "gems": compare(nil, Entries{"a": {Name: "Первый"}})}
}

func TestLeaguePage(t *testing.T) {
	diffs := testChanges()
	result, p, err := (Query{Limit: 2}).Select(diffs)
	if err != nil || p.Matched != 4 || p.NextOffset != 2 || p.Returned != 2 || result["nodes"].Added != 1 || result["nodes"].Entries[0].ID != "x" {
		t.Fatal(p, err, result)
	}
	result, p, err = (Query{Limit: 2, Offset: p.NextOffset}).Select(diffs)
	if err != nil || p.NextOffset != 0 || p.Returned != 2 || result["nodes"].Entries[0].Kind != "removed" || result["nodes"].Entries[1].Kind != "added" {
		t.Fatal(p, err, result)
	}
	summary, p, err := (Query{Summary: true}).Select(diffs)
	if err != nil || p.Returned != 0 || p.Matched != 4 || len(summary["nodes"].Entries) != 0 || len(diffs["nodes"].Entries) != 3 {
		t.Fatal(p, err, summary)
	}
}

func TestLeagueFilters(t *testing.T) {
	for _, text := range []string{"МАНА 10", "Старый", "Новый", "  x ", "15"} {
		result, page, err := (Query{Text: text, Category: "nodes", Kind: "changed"}).Select(testChanges())
		if err != nil || page.Matched != 1 || len(result) != 1 || result["nodes"].Changed != 1 {
			t.Fatal(text, page, err)
		}
	}
	for _, q := range []Query{{Category: "items"}, {Kind: "invalid"}, {Offset: -1}, {Limit: -1}, {Limit: 101}, {Summary: true, Offset: 1}} {
		if _, _, err := q.Select(testChanges()); err == nil {
			t.Fatalf("приняты параметры %+v", q)
		}
	}
}

func TestActionChangesHaveValues(t *testing.T) {
	a := Entry{Levels: []int{1}, Parts: map[int]string{1: "old"}}
	b := Entry{Levels: []int{1, 2}, Parts: map[int]string{1: "new"}}
	d := compare(Entries{"gem": a}, Entries{"gem": b})
	if d.Changed != 1 || !slices.Contains(d.Entries[0].Before, "Вариант 1 — old") || !slices.Contains(d.Entries[0].After, "Уровни [1 2]") {
		t.Fatal(d)
	}
}

func TestClientBuildAloneDoesNotChangeRules(t *testing.T) {
	a := Entry{Effects: "file-a", Parameters: "same"}
	b := Entry{Effects: "file-b", Parameters: "same"}
	if len(differences(a, b)) != 0 {
		t.Fatal("смена номера клиента принята за изменение правил")
	}
	b.Parameters = "different"
	if len(differences(a, b)) != 1 {
		t.Fatal("потеряно изменение правил")
	}
}
