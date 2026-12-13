package resistance

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"testing"
)

func TestClientPenalties(t *testing.T) {
	for _, band := range []struct {
		first, last int
		penalty     float64
	}{
		{1, 15, 0}, {16, 32, -10}, {33, 44, -20}, {45, 53, -30}, {54, 59, -40}, {60, 64, -50}, {65, 100, -60},
	} {
		for level := band.first; level <= band.last; level++ {
			checkArea(t, level, band.penalty)
		}
	}
}

func checkArea(t *testing.T, level int, penalty float64) {
	t.Helper()
	var mods modifier.List
	stats, err := Calculate(level, &mods)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"FireResist", "ColdResist", "LightningResist"} {
		if stats[key] != penalty || stats[key+"Penalty"] != penalty || stats[key+"OverCap"] != 0 || stats[key+"Max"] != 75 {
			t.Fatalf("область %d, %s — %v", level, key, stats)
		}
	}
	if stats["ChaosResist"] != 0 || stats["ChaosResistPenalty"] != 0 || stats["ChaosResistMax"] != 75 {
		t.Fatal(level, stats)
	}
}

func TestInvalidArea(t *testing.T) {
	for _, level := range []int{-1, 0, 101} {
		var mods modifier.List
		if values, err := Calculate(level, &mods); err == nil || values != nil || len(mods) != 0 {
			t.Fatal(level, values, mods)
		}
	}
}
