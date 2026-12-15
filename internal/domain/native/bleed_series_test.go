package native

import (
	"math"
	"testing"
)

func TestBleedOutcomesAndExpiry(t *testing.T) {
	var b BleedSeries
	// Первый удар даёт 20 или 10 урона с равными шансами.
	b.outcomes([]bleedRoll{{3, 20, .5}, {3, 10, .5}})
	b.advance(1)
	// Вторая рана слабее критической, но сильнее обычной.
	b.outcomes([]bleedRoll{{4, 14, 1}})
	if got := b.Mean(5); math.Abs(got-(15+17*2+14)/5.) > 1e-8 {
		t.Fatal(got)
	}
}

func TestBleedMissAndOverlap(t *testing.T) {
	var b BleedSeries
	b.outcomes([]bleedRoll{{4, 10, .5}})
	b.outcomes([]bleedRoll{{4, 10, .5}})
	if got := b.Mean(4); got != 7.5 {
		t.Fatal(got)
	}
}
