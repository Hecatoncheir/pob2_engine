package league

import "testing"

func TestCompareGemProperties(t *testing.T) {
	a := Entry{Effects: "a", Description: []string{"урон 100"}}
	b := a
	b.Effects = "b"
	if len(differences(a, b)) != 1 {
		t.Fatal("потеряно изменение таблиц")
	}
	b = a
	b.Description = []string{"урон 200"}
	if len(differences(a, b)) != 1 {
		t.Fatal("потеряно изменение описания")
	}
}
