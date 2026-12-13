package native

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/resource"
)

func TestResourcesForEveryClass(t *testing.T) {
	starts := map[string][2]float64{
		"Warrior": {58, 48}, "Witch": {42, 64}, "Sorceress": {42, 64},
		"Ranger": {42, 48}, "Huntress": {42, 48}, "Shadow": {42, 56}, "Monk": {42, 56},
		"Duelist": {50, 48}, "Mercenary": {50, 48}, "Druid": {50, 56},
	}
	for name, start := range starts {
		checkLevel(t, name, 1, start[0], start[1])
		checkLevel(t, name, 100, start[0]+1188, start[1]+396)
	}
}

func checkLevel(t *testing.T, name string, level int, life, mana float64) {
	t.Helper()
	r, err := Calculate(Plan{Version: 1, Class: name, Level: level}, "")
	if err != nil {
		t.Fatal(err)
	}
	want := resource.Values{Life: life, Mana: mana}
	if r.Totals.Values != want || r.Available != want || r.Level != level || r.Status != "complete" {
		t.Fatalf("%s, уровень %d — %+v, ожидалось %+v", name, level, r.Totals, want)
	}
}

func TestAscendancyResources(t *testing.T) {
	data, err := os.ReadFile("../../../testdata/native/resources.json")
	if err != nil {
		t.Fatal(err)
	}
	var p Plan
	if err = json.Unmarshal(data, &p); err != nil {
		t.Fatal(err)
	}
	r, err := Calculate(p, "")
	if err != nil {
		t.Fatal(err)
	}
	if r.Totals.Values != (resource.Values{Life: 311, Mana: 148, Spirit: 42}) || r.Reserved != (resource.Values{Life: 103, Mana: 12, Spirit: 40}) || r.Available != (resource.Values{Life: 208, Mana: 136, Spirit: 2}) {
		t.Fatal(r.Totals, r.Reserved, r.Available)
	}
	if r.Tree != "1.0.0" || r.Status != "complete" || len(r.Issues) != 0 {
		t.Fatal(r.Tree, r.Status, r.Issues)
	}
}

func TestResourceOverrides(t *testing.T) {
	for _, tc := range []struct {
		name string
		id   int
		want resource.Values
	}{
		{"Warrior", 51749, resource.Values{Life: 310, Spirit: 30}},
		{"Witch", 56349, resource.Values{Life: 1, Mana: 148, Spirit: 30}},
		{"Witch", 14793, resource.Values{Life: 294, Mana: 148}},
	} {
		r, err := Calculate(Plan{Version: 1, Class: tc.name, Level: 22, Targets: []int{tc.id}, Base: Base{Values: resource.Values{Spirit: 30}}}, "")
		if err != nil || r.Totals.Values != tc.want || r.Status != "partial" {
			t.Fatal(tc.id, err, r)
		}
	}
}

func TestInvalidResources(t *testing.T) {
	for _, p := range []Plan{{Level: -1}, {Level: 101}, {Reserved: resource.Values{Spirit: -1}}, {Reserved: resource.Values{Mana: 0.5}}, {Base: Base{Values: resource.Values{Life: -1}}}} {
		p.Version, p.Class = 1, "Warrior"
		if _, err := Calculate(p, ""); err == nil {
			t.Errorf("принят некорректный план %+v", p)
		}
	}
}
