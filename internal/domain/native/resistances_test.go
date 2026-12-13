package native

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/resistance"
)

func checkResistances(t *testing.T, plan Plan, want map[string]float64) {
	t.Helper()
	result, err := Calculate(plan, "")
	if err != nil {
		t.Fatal(err)
	}
	if result.Tree != "1.0.0" {
		t.Fatal(result.Tree)
	}
	for key, expected := range want {
		if v, ok := result.Resistances[key]; !ok || v != expected {
			t.Errorf("%s = %v, ожидалось %v, все значения %v", key, v, expected, result.Resistances)
		}
	}
}

func TestPlanResistances(t *testing.T) {
	data, err := os.ReadFile("../../../testdata/native/resistances.json")
	if err != nil {
		t.Fatal(err)
	}
	var p Plan
	if err = json.Unmarshal(data, &p); err != nil {
		t.Fatal(err)
	}
	checkResistances(t, p, map[string]float64{
		"AreaLevel": 65, "FireResistTotal": 165, "FireResistPenalty": -60, "FireResistUncapped": 105,
		"FireResistMax": 90, "FireResist": 90, "FireResistOverCap": 15,
		"ColdResistMax": 71, "ColdResist": 71, "ColdResistOverCap": 0,
		"LightningResist": -26, "LightningResistOverCap": 0,
		"ChaosResistPenalty": 0, "ChaosResistMax": 80, "ChaosResist": 80, "ChaosResistOverCap": 13,
	})
}

func TestResistancePassives(t *testing.T) {
	checkResistances(t, Plan{Version: 1, Class: "Warrior", Targets: []int{9928}, AreaLevel: 16},
		map[string]float64{"ColdResistMax": 76, "ColdResist": 0, "ColdResistTotal": 10})
	checkResistances(t, Plan{Version: 1, Class: "Huntress", AscendancyID: 3, Targets: []int{17058}, Level: 100},
		map[string]float64{"AreaLevel": 1, "FireResist": -20, "ColdResist": -20, "LightningResist": -20, "ChaosResist": 0})
	checkResistances(t, Plan{Version: 1, Class: "Monk", AscendancyID: 3, Targets: []int{59759}, Resistances: resistance.Values{Chaos: 45}},
		map[string]float64{"ChaosResistMax": 85, "ChaosResist": 85, "ChaosResistTotal": 104, "ChaosResistOverCap": 19})
}

func TestConditionalMaximumIsNotPermanent(t *testing.T) {
	r, err := Allocated("Warrior", 0, []int{4547, 34473}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	stats, err := resistance.Calculate(1, &r.Modifiers)
	if err != nil || len(r.Issues) == 0 || stats["FireResistMax"] != 75 || stats["FireResist"] != 3 || stats["ChaosResist"] != -7 {
		t.Fatal(stats, r.Issues, err)
	}
}
