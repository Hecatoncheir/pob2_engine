package native

import "testing"

func TestDirectPartsAfterDefences(t *testing.T) {
	d := SkillDamage{
		Stats:  map[string]float64{"PhysicalAverage": 40, "ColdAverage": 60},
		Target: Target{HitsPerUse: 2, Resist: map[string]float64{"Cold": 25}},
	}
	if got := d.DirectParts().Total(); got != 170 {
		t.Fatalf("Получено %v, ожидалось 170", got)
	}
}
