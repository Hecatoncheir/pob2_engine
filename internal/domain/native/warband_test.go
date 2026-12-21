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

func TestWarbandOverview(t *testing.T) {
	flags := Conditions{}
	for _, selected := range []int{0, 2349, 40578, 52449} {
		flags.SelectWarband(WarbandGem(selected))
		positions, err := flags.Overview("Duelist", 1, []int{635}, nil)
		if err != nil {
			t.Fatal(err)
		}
		nodes := warbandPositions(positions)
		checkEdges(t, "Duelist", nodes)
		if len(nodes) != 25 || len(nodes[635].Edges) != 5 {
			t.Fatal(selected, len(nodes), nodes[635].Edges)
		}
		if selected != 0 && nodes[selected].ID != selected {
			t.Fatal(selected)
		}
	}
}

func warbandPositions(positions []Position) map[int]Position {
	nodes := map[int]Position{}
	for _, p := range positions {
		if p.Branch == "Duelist1" {
			nodes[p.ID] = p
		}
	}
	return nodes
}
