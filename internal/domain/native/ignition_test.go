package native

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func TestPulseIgniteWindows(t *testing.T) {
	duration := clientmeta.Ailments().IgniteSeconds
	for _, tc := range []struct {
		chance, want float64
		hits         []FireAttempt
	}{
		{100, 0, []FireAttempt{{At: 10}}},
		{100, 1, []FireAttempt{{At: 9}}},
		{100, 2 + duration, []FireAttempt{{At: 1}, {At: 3}}},
		{100, 1 + duration, []FireAttempt{{At: 1}, {At: 9}}},
		{50, 1.25, []FireAttempt{{At: 8}, {At: 9}}},
	} {
		d := SkillDamage{Stats: map[string]float64{"FireAverage": 100}, Target: Target{Chance: map[string]float64{"Ignite": tc.chance}}}
		dps, active := d.PulseIgnite(tc.hits, 10)
		if math.Abs(active-tc.want) > 1e-9 || math.Abs(dps-tc.want*clientmeta.Ailments().IgnitePct/10) > 1e-9 {
			t.Fatal(tc, dps, active)
		}
	}
}

func TestBreakBonusFollowsRate(t *testing.T) {
	d := SkillDamage{Stats: map[string]float64{"PhysicalAverage": 100, "HitChance": 50}, Target: Target{BrokenArmour: true, HitsPerUse: 2}}
	for _, rate := range []float64{0, .4, 3} {
		want := d.Target.PhysicalTakenPct() * rate
		if got := d.Calculate(rate, nil).BreakBonus; math.Abs(got-want) > 1e-9 {
			t.Fatal(rate, got, want)
		}
	}
}
