package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
)

type cryEcho struct {
	count                            int
	delay, wait, ready, area, growth float64
}

func (f *fight) prepareCryEcho(g *damageGroup, m build.Model, r *calculation.Result) {
	n := int(g.bonus("CryRepeats"))
	if g.bonus("ExertOnIce") > 0 {
		r.Stats["CryIceBonus"] = 0
	}
	if n <= 0 {
		return
	}
	f.independent = true
	metres := g.bonus("CryDistance") / 10
	speed := configured(m, "warcryMovementRate", 0)
	start := configured(m, "warcryStartDistance", metres)
	c := &cryEcho{count: n, delay: g.bonus("CryDelayMS") / 1000, area: 100 + g.bonus("EchoArea"), growth: g.bonus("CryAreaPerEcho")}
	c.wait = walkTime(metres, speed)
	c.ready = walkTime(metres-start, speed)
	g.support.cry.echo = c
	r.Stats["RequiredTravelMetres"] = metres
	r.Stats["CryEchoDelay"] = c.delay
	r.Stats["CryEchoes"] = 0
	r.Stats["CryEffectivePower"] = g.cryPower(f.cry.power)
	assumption(r, "warcry.travel", "По умолчанию путь до первого клича уже пройден. Для следующих задайте среднюю скорость между применениями. Цель остаётся в радиусе каждого повтора.")
}

func walkTime(distance, speed float64) float64 {
	if distance <= 0 {
		return 0
	}
	if speed <= 0 {
		return math.Inf(1)
	}
	return distance / speed
}

func (f *fight) warcryRage(g *damageGroup) float64 {
	if g.support.cry.echo == nil {
		return g.bonus("WarcryRage")
	}
	return math.Floor(g.cryPower(f.cry.power)/5) * g.bonus("RagePerFivePower")
}

func (g *damageGroup) cryPower(power float64) float64 {
	if g.support.cry.echo == nil {
		return power
	}
	return power * max(0, 1+g.bonus("CryPowerMore")/100)
}

func (g *damageGroup) cryWait() float64 {
	if c := g.support.cry.echo; c != nil {
		return c.ready
	}
	return 0
}

func (g *damageGroup) resetCryTravel(at float64) {
	if c := g.support.cry.echo; c != nil {
		c.ready = at + c.wait
	}
}

func (f *fight) queueCryEchoes(g *damageGroup) {
	c := g.support.cry.echo
	if c == nil {
		return
	}
	f.gems.add("CryEchoSources", 1)
	for i := 1; i <= c.count; i++ {
		at := f.now + float64(i)*c.delay
		if at <= f.seconds+timeEpsilon {
			f.queueAttack(scheduledAttack{at: at, hit: g, cryEcho: i})
		}
	}
}

// Эхо не считается новым применением. У него нет цены, расхода
// заряда или собственного ряда повторов.
func (f *fight) repeatCry(g *damageGroup, n int) {
	c := g.support.cry.echo
	f.gems.add("CryEchoes", 1)
	area := c.area * (1 + c.growth*float64(n)/100)
	s := f.gems.stats
	s["CryPeakAreaPct"] = max(s["CryPeakAreaPct"], area)
	if g.sequence != nil {
		f.runSequence(g)
		return
	}
	f.breakObjects(g)
	f.strike(g, 1)
	f.seismicWaves(g, 1)
}
