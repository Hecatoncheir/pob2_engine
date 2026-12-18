package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type revelryState struct {
	bleed                                                native.BleedSeries
	forced                                               bool
	rage, interval, ready, life, delay, lifetime, chance float64
	credit, hit                                          remainder
	pickups                                              []float64
}

func (f *fight) setupRevelry(m build.Model, r *calculation.Result) {
	s := r.Stats
	v := &f.gems.standards.feast
	s["FuriousRageGained"], s["FuriousRemnantsCollected"] = 0, 0
	v.forced = m.Config["enemyBleeding"].Value == "true"
	v.rage, v.interval = s["FuriousRage"], s["FuriousInterval"]
	v.life = s["Life"] * s["FuriousLifePct"] / 100
	v.delay = configured(m, "furiousRemnantDelay", 0)
	v.lifetime, v.chance = s["FuriousLifetime"], s["FuriousKillPct"]/100
	if m.Config["skipRemnants"].Value == "true" {
		v.delay = v.lifetime
	}
	if f.rage.cap == 0 {
		f.rage.cap = 30 + r.Modifiers.Resolve("MaxRageBonus", nil).Base
		f.rage.current = min(f.rage.cap, configured(m, "currentRage", 0))
	}
}

func (f *fight) revelryHit(g *damageGroup, chance, more float64) {
	v := &f.gems.standards.feast
	if v.rage <= 0 || g.minion {
		return
	}
	if f.now+timeEpsilon >= v.ready && v.hit.take(min(1, g.damage.ExpectedHits())) > 0 {
		f.furiousRemnant(false)
	}
	v.bleed.Add(g.damage, f.now, chance, more)
}

func (f *fight) furiousRemnant(kill bool) {
	v := &f.gems.standards.feast
	if v.rage <= 0 {
		return
	}
	if !v.forced {
		if loss, _ := v.bleed.Window(f.now, f.seconds); loss <= 0 {
			return
		}
	}
	if kill {
		if v.credit.take(v.chance) == 0 {
			return
		}
	} else {
		v.ready = f.now + v.interval
	}
	f.gems.add("FuriousRemnants", 1)
	if v.delay >= v.lifetime {
		return
	}
	v.pickups = append(v.pickups, f.now+v.delay)
	f.collectFury()
}
func (v *revelryState) boundary(stop float64) float64 {
	if len(v.pickups) > 0 {
		return min(stop, v.pickups[0])
	}
	return stop
}
func (f *fight) collectFury() {
	v := &f.gems.standards.feast
	for len(v.pickups) > 0 && v.pickups[0] <= f.now+timeEpsilon {
		v.pickups = v.pickups[1:]
		if !f.takeRemnant("Furious", v.rage) {
			continue
		}
		before, life := f.rage.current, f.life.current
		f.rage.restore(v.rage)
		f.darkLimit()
		f.life.restore(v.life * math.Floor(f.rage.current/5))
		f.gems.add("FuriousRageGained", f.rage.current-before)
		f.gems.add("FuriousLifeRecovered", f.life.current-life)
		f.gems.add("FuriousRemnantsCollected", 1)
	}
}
