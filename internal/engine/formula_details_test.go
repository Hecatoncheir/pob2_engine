package engine

import "testing"

func TestFormulaDetails(t *testing.T) {
	s := map[string]float64{"FullDPS": 27, "FullHitDPS": 12, "FullDotDPS": 8, "FullAilmentDPS": 7, "Life": 200, "LifeReserved": 20, "LifeUnreserved": 180, "ManaUnreserved": 15}
	rows := formulaDetails(s)
	if len(rows) != 2 || rows[0].Stat != "FullDPS" || rows[1].Inputs["pool"] != 200 {
		t.Fatalf("неверный список формул: %+v", rows)
	}
	steps := rows[0].Steps
	if len(steps) != 2 || steps[0].ID != "combined_dps" || steps[1].Value != 27 {
		t.Fatal(steps)
	}
	s["StormTrials"] = 100
	s["LifeUnreserved"] = 200
	if got := formulaDetails(s); len(got) != 0 {
		t.Fatal(got)
	}
}
