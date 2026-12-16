package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// KeywordPopups, Jagged Ground, снимок 27398086. Замедление относится
// к передвижению цели, а не к частоте её атак.
const jaggedSlowPct = 40

type jaggedSource struct {
	cost, slamMS, aftershockMS, slow, taken float64
	pending                                 bool
	slams, aftershocks                      float64
}

func (p *rotationPlan) prepareGround(r *calculation.Result) {
	for _, g := range p.manual {
		if g.bonus("CreatesJagged") <= 0 {
			if g.bonus("UnstableGround") > 0 {
				assumption(r, "support.jagged.source", "«Неустойчивая земля» усиливает только области, созданные самим умением. В этой группе нет источника вздыбленной земли.")
			}
			continue
		}
		g.ground = g.groundSource()
		assumption(r, "support.jagged", "Цель остаётся в области после попадания сотрясения или повторного толчка. Перекрывающиеся области не суммируются. Для периодического урона используется средний эффект за бой.")
	}
}

func (g *damageGroup) groundDuration() modifier.Amount {
	mods := g.damage.Mods
	duration := mods.Resolve("JaggedGroundDuration", nil)
	skill := mods.Resolve("SkillDuration", nil)
	duration.Increased += skill.Increased
	duration.MoreFactor *= skill.MoreFactor
	return duration
}

func (g *damageGroup) groundSource() *jaggedSource {
	mods := g.damage.Mods
	duration := g.groundDuration()
	slow := mods.Resolve("JaggedGroundMagnitude", nil).Apply(jaggedSlowPct, modifier.Exact)
	a := &jaggedSource{slow: max(0, min(slow, 100)), taken: g.bonus("UnstableGround")}
	if g.bonus("JaggedOnCharge") > 0 {
		a.cost = g.bonus("JaggedCost")
		a.slamMS = duration.Apply(g.bonus("JaggedSlamMS"), modifier.Exact)
	}
	if g.bonus("JaggedAftershock") > 0 {
		a.aftershockMS = duration.Apply(g.bonus("JaggedAftershockMS"), modifier.Exact)
	}
	return a
}

func (f *fight) payGround(g *damageGroup) {
	a := g.ground
	if a == nil || a.cost <= 0 {
		return
	}
	a.pending = f.charges.consume(g, endurance, a.cost) >= a.cost
}

func (f *fight) placeChargedGround(g *damageGroup) {
	a := g.ground
	if a == nil || !a.pending {
		return
	}
	a.pending = false
	a.slams++
	f.ground.place(f.now, f.seconds, a.slamMS, a)
}

func (f *fight) placeAftershockGround(g *damageGroup) {
	a := g.ground
	if a == nil || a.aftershockMS <= 0 {
		return
	}
	a.aftershocks++
	f.ground.place(f.now, f.seconds, a.aftershockMS, a)
}

func (a *jaggedSource) report(s map[string]float64, prefix string) {
	if a == nil {
		return
	}
	s[prefix+"JaggedSlams"] = a.slams
	s[prefix+"JaggedAftershocks"] = a.aftershocks
	s[prefix+"JaggedSlamSeconds"] = a.slamMS / 1000
	s[prefix+"JaggedAftershockSeconds"] = a.aftershockMS / 1000
}

// Для двух свойств области сроки различаются. Обычная земля может
// продлить замедление без продления эффекта «Неустойчивой земли».
type jaggedFloor struct {
	active, unstable buffWindow
	slow             float64
}

func (j *jaggedFloor) place(now, stop, ms float64, a *jaggedSource) {
	j.active.start(now, stop, ms, 1)
	j.unstable.start(now, stop, ms, a.taken)
	j.slow = max(j.slow, a.slow)
}

func (j jaggedFloor) bonusAt(now float64) float64 {
	return j.unstable.at(now) / 100
}

func (j jaggedFloor) report(s map[string]float64, seconds float64) {
	if j.active.uptime <= 0 || seconds <= 0 {
		return
	}
	s["JaggedGroundSeconds"] = j.active.uptime
	s["JaggedGroundPeakSlowPct"] = j.slow
	s["UnstableGroundSeconds"] = j.unstable.uptime
	s["JaggedMeanTakenPct"] = j.unstable.value * j.unstable.uptime / seconds
}

func (g *damageGroup) groundTaken(s map[string]float64) float64 {
	if g.weight <= 0 {
		return s["JaggedMeanTakenPct"] / 100
	}
	return g.groundBonus / g.weight
}
