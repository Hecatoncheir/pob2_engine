package engine

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

type ravenCull struct {
	owner                  *damageGroup
	threshold, life, extra float64
}

func (a *actionSeries) prepareRavens(m build.Model, r *calculation.Result, c *creature, seconds float64) {
	switch a.Root.ID {
	case "SummonMistRavenPlayer":
		threshold := effectiveCullThreshold(r, clientmeta.Hazards().Cull[enemyRank(m)], a.owner.bonus("CullBonus"))
		c.order.actor.raven = &ravenCull{a.owner, threshold, configured(m, "enemyLifePct", 100), a.root("chance_to_gain_1_more_frenzy_charge_%") / 100}
		r.Stats[fmt.Sprintf("Group%dRavenCullThreshold", a.owner.index)] = threshold
		assumption(r, "gem.raven", "Пикирование по одной выбранной цели. Здоровье проверяется перед попаданием. Дополнительный заряд учитывается по средней вероятности.")
	case "SummonSpiralingConspiracyPlayer":
		if (c.unique || m.Config["enemyRare"].Value == "true") && withinPresence(m, r) {
			ms := a.root("tangmazu_raven_added_to_your_flock_every_x_msec_a_rare_or_unique_enemy_is_in_your_presence")
			c.presenceRavens(ms / 1000)
		}
		c.killedRavens(m, seconds, a.root("tangmazu_raven_added_to_your_flock_every_x_power_of_enemies_killed"))
		slices.SortStableFunc(c.arrivals, func(a, b ravenArrival) int { return cmp.Compare(a.at, b.at) })
		assumption(r, "gem.flock", "Убийства распределены равномерно по бою. Сила каждого убитого противника берётся из условий. Редкая или уникальная цель остаётся в присутствии, пока доступна стая.")
	}
}

func (v *ravenCull) strike(f *fight) {
	s := f.gems.stats
	if s["RavenCulls"] > 0 || v.life <= 0 || v.life > v.threshold {
		return
	}
	s["RavenCulls"] = 1
	s["RavenCullSeconds"] = f.now
	gained := f.charges.pools[frenzy].gained
	f.charges.grant(f.now, v.owner, frenzy, 1+v.extra)
	s["RavenFrenzyGained"] = f.charges.pools[frenzy].gained - gained
}

type ravenArrival struct{ at, count float64 }

func (c *creature) presenceRavens(period float64) {
	if period <= 0 {
		return
	}
	for at := period; at <= c.stop+timeEpsilon; at += period {
		c.arrivals = append(c.arrivals, ravenArrival{at, 1})
	}
}

func (c *creature) killedRavens(m build.Model, seconds, per float64) {
	kills := min(1000, int(configured(m, "baseKills", 0)))
	if per <= 0 || kills <= 0 {
		return
	}
	power := configured(m, "enemyPower", 1)
	remainder := 0.
	for i := 1; i <= kills; i++ {
		at := seconds * float64(i) / float64(kills)
		if at > c.stop+timeEpsilon {
			break
		}
		remainder += power
		added := math.Floor(remainder / per)
		remainder -= added * per
		if added > 0 {
			c.arrivals = append(c.arrivals, ravenArrival{at, added})
		}
	}
}

func (c *creature) flockReady() float64 {
	need := c.profile.Command.Stats["display_commanded_skill_ravens_expended"] - c.flock
	if need <= 0 {
		return 0
	}
	for _, v := range c.arrivals {
		need -= v.count
		if need <= 0 {
			return v.at
		}
	}
	return math.Inf(1)
}

func (c *creature) swarm(until float64) {
	if c.basic == nil || c.basic.actor.dot <= 0 {
		return
	}
	for len(c.arrivals) > 0 && c.arrivals[0].at <= until+timeEpsilon {
		v := c.arrivals[0]
		c.accumulateFlock(v.at)
		c.arrivals = c.arrivals[1:]
		c.flock += v.count
		c.joined += v.count
	}
	c.accumulateFlock(until)
}
