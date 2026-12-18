package native

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func TestBleedOutcomesAndExpiry(t *testing.T) {
	var b BleedSeries
	// Первый удар даёт 20 или 10 урона с равными шансами.
	b.outcomes([]bleedRoll{{end: 3, strength: 20, chance: .5}, {end: 3, strength: 10, chance: .5}})
	b.advance(1)
	// Вторая рана слабее критической, но сильнее обычной.
	b.outcomes([]bleedRoll{{end: 4, strength: 14, chance: 1}})
	if got := b.Mean(5); math.Abs(got-(15+17*2+14)/5.) > 1e-8 {
		t.Fatal(got)
	}
}

func TestBleedMissAndOverlap(t *testing.T) {
	var b BleedSeries
	b.outcomes([]bleedRoll{{end: 4, strength: 10, chance: .5}})
	b.outcomes([]bleedRoll{{end: 4, strength: 10, chance: .5}})
	if got := b.Mean(4); got != 7.5 {
		t.Fatal(got)
	}
}

func TestBleedEventsRequirePhysicalHit(t *testing.T) {
	d := SkillDamage{Stats: map[string]float64{"HitChance": 50, "FireAverage": 25}, Target: Target{HitsPerUse: 3, Chance: map[string]float64{"Bleed": 40}}}
	if d.ExpectedBleeds(100) != 0 {
		t.Fatal("Удар без физического урона наложил кровотечение")
	}
	d.Mods.Add("ElementalBleed", modifier.Base, 1, "test")
	if got := d.ExpectedBleeds(0); math.Abs(got-.6) > 1e-8 {
		t.Fatal(got)
	}
	if got := d.ExpectedBleeds(100); got != 1.5 {
		t.Fatal(got)
	}
	d.Mods.Add("CannotBleed", modifier.Base, 1, "test")
	if d.ExpectedBleeds(100) != 0 {
		t.Fatal("Запрет кровотечения не сработал")
	}
}

func TestAggravateOnlyRemainingBleed(t *testing.T) {
	var b BleedSeries
	b.outcomes([]bleedRoll{{end: 4, strength: 10, chance: 1, maximum: 20}})
	b.advance(1)
	b.aggravate(.5)
	b.advance(2)
	b.aggravate(1)
	b.aggravate(1)
	if got := b.Mean(5); got != (10+15+20*2)/5. {
		t.Fatal(got)
	}
}
