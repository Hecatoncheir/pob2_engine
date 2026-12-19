package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func TestEnduringImpactNeedsHeavyStun(t *testing.T) {
	for _, tc := range []struct{ chance, want float64 }{{10, 2}, {15, 3}} {
		f := fight{}
		f.charges.enemyPower = 10
		f.charges.primed = true
		f.charges.pools[endurance].limit = 10
		f.charges.pools[endurance].duration = 10
		g := &damageGroup{}
		g.damage.Stats = map[string]float64{}
		g.damage.Mods.Add("StunCharge", modifier.Base, tc.chance, "support")
		f.charges.onHit(0, g)
		if f.charges.pools[endurance].current != 0 {
			t.Error("Готовность к оглушению дала заряд до оглушения")
		}
		f.charges.primed = false
		f.heavyStun(g)
		f.heavyStun(g)
		if got := f.charges.pools[endurance].current; got != tc.want {
			t.Errorf("Два оглушения цели с силой 10 дали %g зарядов вместо %g", got, tc.want)
		}
	}
}
