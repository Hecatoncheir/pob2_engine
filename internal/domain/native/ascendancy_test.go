package native

import "testing"

func TestAscendancies(t *testing.T) {
	data, err := official()
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for name, base := range data.Classes {
		for i, b := range base.Branches {
			if b.Name == "" {
				continue
			}
			count++
			checkBranch(t, name, i+1, b.Start)
		}
	}
	if count != 27 {
		t.Fatal(count)
	}
}

func checkBranch(t *testing.T, name string, asc, start int) {
	t.Helper()
	nodes, err := Positions(name, asc)
	if err != nil {
		t.Fatal(err)
	}
	branch := map[int]Position{}
	for _, n := range nodes {
		if n.Branch != "" {
			branch[n.ID] = n
		}
	}
	if branch[start].Kind != "AscendClassStart" || len(branch) < 2 {
		t.Fatal(name, asc)
	}
	checkEdges(t, name, branch)
}
func checkEdges(t *testing.T, name string, branch map[int]Position) {
	t.Helper()
	for id, n := range branch {
		if len(n.Lines) == 0 && n.Kind != "Socket" {
			t.Errorf("%s: нет описания %d", name, id)
		}
		for _, next := range n.Edges {
			if _, ok := branch[next]; !ok {
				t.Errorf("%s: ребро выходит за пределы восхождения %d", name, next)
			}
		}
	}
}

func TestAscendancySelection(t *testing.T) {
	if _, err := Positions("Ranger", 2); err == nil {
		t.Fatal("доступно пустое восхождение")
	}
	if _, err := Path("Warrior", 2, nil, 19424); err == nil {
		t.Fatal("доступна чужая ветвь")
	}
	p, err := Lookup("Witch", 4, 23352)
	if err != nil || p.Name != "Rupture the Flesh" {
		t.Fatal("не применена замена Лича", err)
	}
	r, err := Calculate(Plan{Version: 1, Class: "Warrior", AscendancyID: 1, Targets: []int{3936, 29323}}, "")
	if err != nil || r.Points != 1 || r.AscendancyPoints != 1 || r.Stats["armourPct"] != 20 {
		t.Fatal(r, err)
	}
}

func TestOverviewLich(t *testing.T) {
	for _, asc := range []int{3, 4} {
		active, err := Inspect("Witch", asc, 23352)
		if err != nil || active.Preview || (active.Name == "Rupture the Flesh") != (asc == 4) {
			t.Fatal(active, err)
		}
		preview, err := Inspect("Witch", asc, 23352+alternateView)
		if err != nil || !preview.Preview || active.Name == preview.Name || preview.SourceID != active.ID {
			t.Fatal(preview, err)
		}
		if _, err := Lookup("Witch", asc, preview.ID); err == nil {
			t.Fatal("позиция просмотра попала в сборку")
		}
	}
}
