package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"math"
)

type eclipseWindow struct {
	skill                                                      *damageGroup
	shades                                                     []*bladeSeries
	eclipse                                                    bool
	gainFactor, gloryRate, drain, interval, change, next, rate float64
	retain                                                     remainder
}

func (f *fight) startEclipse(g *damageGroup) {
	v := &f.gems.night
	a := g.rite
	v.eclipse = true
	v.gainFactor = 1 + a.value("darkness_gained_+%_final_from_eclipse_to_grant")/100
	v.drain = a.value("eclipse_base_darkness_drain_per_minute") / 60
	v.interval = a.value("eclipse_darkness_drain_update_delay_ms") / 1000
	v.change = v.drain * a.value("eclipse_darkness_drain_+%") / 100
	v.next = f.now + a.value("eclipse_duration_until_darkness_drain_starts_ms")/1000
	v.rate = 0
	if v.retain.take(g.damage.Stats["EclipseKeepChance"]/100) > 0 {
		u := &g.support.combat
		u.current = .4 * u.need
		u.spent -= u.current
	}
}
func (v *eclipseWindow) source(g *damageGroup) {
	v.skill = g
	v.gloryRate = g.damage.Mods.Resolve("GloryGeneration", nil).Apply(g.rite.value("active_skill_generates_%_of_darkness_gained_as_glory"), modifier.Exact) / 100
}

func (v *darknessState) boundary(end float64) float64 {
	if len(v.engulf.arrivals) > 0 {
		end = min(end, v.engulf.arrivals[0])
	}
	if v.eclipse {
		return min(end, v.next)
	}
	return end
}

func (f *fight) advanceDarkness(now float64) {
	v := &f.gems.night
	if !v.enabled {
		return
	}
	f.darkLimit()
	if v.eclipse {
		f.drainEclipse(now)
	} else {
		loss := min(v.pool.current, max(0, now-max(f.now, v.decayFrom))*v.decayRate)
		v.pool.current -= loss
		v.pool.lost += loss
		f.darkGain(now, v.regen*max(0, min(now, v.critUntil)-f.now))
	}
	f.collectDarkness(now)
}

func (f *fight) drainEclipse(now float64) {
	v := &f.gems.night
	dt := now - f.now
	regen := v.regen * max(0, min(now, v.critUntil)-f.now)
	f.darkGain(now, regen)
	active := dt
	if v.rate > 0 {
		active = min(dt, v.pool.current/v.rate)
	}
	loss := min(v.pool.current, dt*v.rate)
	v.pool.current -= loss
	v.pool.lost += loss
	f.gems.add("EclipseSeconds", active)
	v.holdShades(f.now, active)
	if v.pool.current <= timeEpsilon {
		v.eclipse = false
		return
	}
	if now+timeEpsilon < v.next {
		return
	}
	if v.rate == 0 {
		v.rate = v.drain
	} else {
		v.rate += v.change
	}
	v.next += math.Max(timeEpsilon, v.interval)
}

func (v *eclipseWindow) holdShades(now, active float64) {
	for _, b := range v.shades {
		for i, t := range b.expiry {
			if t > now {
				b.expiry[i] += active
			}
		}
	}
}
