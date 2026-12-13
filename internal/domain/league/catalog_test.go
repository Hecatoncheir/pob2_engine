package league

import "testing"

func TestComparisonAcrossFormats(t *testing.T) {
	a := Entry{Effects: "a", Description: []string{"урон 100"}}
	b := Entry{Effects: "b", Description: a.Description, Format: 2}
	if len(differences(a, b)) != 0 {
		t.Fatal("несопоставимые контрольные суммы приняты за изменение")
	}
	b.Description = []string{"урон 200"}
	if len(differences(a, b)) != 1 {
		t.Fatal("потеряно изменение свойств")
	}
	b.Description = a.Description
	a.Format = b.Format
	if len(differences(a, b)) != 1 {
		t.Fatal("потеряно изменение таблиц")
	}
}
