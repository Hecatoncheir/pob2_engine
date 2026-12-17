package native

import (
	"math"
	"testing"
)

func TestBifurcateRollsAndCap(t *testing.T) {
	for _, tc := range []struct{ chance, want, expectedBonus float64 }{{5, 9.75, 10}, {50, 75, 100}, {95, 75, 100}} {
		chance, bonus := bifurcate(tc.chance, 100, 50)
		if math.Abs(chance-tc.want) > 1e-9 || math.Abs(chance*bonus/100-tc.expectedBonus) > 1e-9 {
			t.Fatalf("Базовый шанс %v, итоговый %v, условная прибавка %v", tc.chance, chance, bonus)
		}
	}
}
