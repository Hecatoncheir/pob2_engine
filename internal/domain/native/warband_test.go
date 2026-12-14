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
