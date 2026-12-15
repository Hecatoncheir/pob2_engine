package native

import "testing"

func TestWarbandPlaceholdersAreUnavailable(t *testing.T) {
	for _, id := range []int{2714, 65349, 56149, 36093} {
		p, err := Lookup("Duelist", 1, id)
		if err != nil || !p.Locked {
			t.Fatal(id, p, err)
		}
		if _, err := HoverRoute("Duelist", 1, []int{635}, p, nil); err == nil {
			t.Fatalf("Доступна позиция отряда %d", id)
		}
	}
	p, err := Lookup("Duelist", 1, 635)
	if err != nil || p.Locked {
		t.Fatal(p, err)
	}
}

func TestWarbandRoutes(t *testing.T) {
	for _, id := range []int{2349, 40578, 52449} {
		if _, err := Path("Duelist", 1, []int{635}, id); err != nil {
			t.Fatal(id, err)
		}
	}
	if _, err := Path("Duelist", 1, []int{635, 2349}, 52449); err == nil {
		t.Fatal("Объединены разные отряды")
	}
	if _, err := Path("Duelist", 1, []int{635, 2349}, 5252); err != nil {
		t.Fatal(err)
	}
}
