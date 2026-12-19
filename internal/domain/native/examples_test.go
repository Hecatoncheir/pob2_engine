package native

import (
	"encoding/json"
	"os"
	"testing"
)

// Ожидаемые значения получены из таблиц, без экипировки, пассивов и наград.
func TestClassExamples(t *testing.T) {
	var data struct {
		Tree, Client string
		Examples     []struct {
			Name          string
			Level, Points int
			Life, Mana    float64
		}
	}
	raw, err := os.ReadFile("../../../testdata/native/classes.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	if data.Tree != "1.0.0" || data.Client != "27491293" || len(data.Examples) != 20 {
		t.Fatal("проверьте версию и набор классов")
	}
	for _, test := range data.Examples {
		r, err := Calculate(Plan{Class: test.Name, Version: 1, Level: test.Level}, "")
		if err != nil {
			t.Fatal(err)
		}
		if r.Totals.Life != test.Life || r.Totals.Mana != test.Mana || r.Totals.Spirit != 0 || r.Totals.Evasion != 7 || r.Budget.Remaining[0] != test.Points {
			t.Errorf("%s, уровень %d — %+v, очки %+v", test.Name, test.Level, r.Totals, r.Budget)
		}
	}
}
