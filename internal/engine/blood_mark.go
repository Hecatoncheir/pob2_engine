package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type bloodMark struct {
	active                                          bool
	bleed                                           native.BleedSeries
	last, start, loss, external, limit, rate, death float64
}

func (a *actionSeries) fragmentReady(g *damageGroup) bool {
	v := a.reaction
	return a.last == g && a.lastUse == g.uses && (v.triggered != g || v.triggerUse != g.uses)
}

func (g *damageGroup) wakeReaction() float64 {
	if g.sequence != nil && g.sequence.kind == "mark" {
		return g.sequence.next
	}
	return 0
}

func (a *actionSeries) markPrey(f *fight) {
	v := &a.reaction.blood
	v.last, v.start = f.now, f.now
	v.loss, v.active = 0, true
	a.planMark(f)
}

func (f *fight) trackMarkedBleed(g *damageGroup, chance, more float64) {
	a := f.chainState.bloodMark
	if a == nil || g.minion {
		return
	}
	v := &a.reaction.blood
	v.bleed.Add(g.damage, f.now, chance, more)
	if v.active {
		a.planMark(f)
	}
}

func (a *actionSeries) planMark(f *fight) {
	v := &a.reaction.blood
	rate, next := v.bleed.Window(f.now, f.seconds)
	v.rate = rate + v.external
	if v.rate > 0 {
		a.owner.ready = f.seconds
		next = a.bloodStunBoundary(f, next)
	} else {
		a.owner.ready = a.expires
		next = min(next, a.expires)
	}
	for _, delay := range []float64{v.death, a.delay} {
		if delay > 0 {
			next = min(next, v.start+delay)
		}
	}
	a.next = next
}

func (a *actionSeries) bloodStunBoundary(f *fight, next float64) float64 {
	v := &a.reaction.blood
	remaining := f.gains.threshold - f.gains.stun
	rate := a.root("hunters_mark_%_of_phys_damage_over_time_as_build_up")
	if remaining <= 0 || v.loss >= v.limit || rate <= 0 {
		return next
	}
	required := remaining * 100 / rate
	if required > v.limit-v.loss {
		return next
	}
	return min(next, f.now+required/v.rate)
}
func (f *fight) accumulateLoss() {
	a := f.chainState.bloodMark
	if a == nil || !a.reaction.blood.active {
		return
	}
	v := &a.reaction.blood
	dt := max(0, f.now-v.last)
	v.last = f.now
	if v.rate <= 0 {
		return
	}
	a.expires += dt
	amount := min(v.limit-v.loss, v.rate*dt)
	v.loss += amount
	gain := amount * a.root("hunters_mark_%_of_phys_damage_over_time_as_build_up") / 100
	f.gains.stun += gain
	f.gems.add("MarkedBloodLoss", amount)
	f.gems.add("StunFromBloodLoss", gain)
	f.gems.add("MarkPausedSeconds", dt)
}

func (a *actionSeries) markTick(f *fight) {
	v := &a.reaction.blood
	elapsed := f.now - v.start + timeEpsilon
	switch {
	case f.gains.threshold > 0 && f.gains.stun+timeEpsilon >= f.gains.threshold:
		f.heavyStun(a.owner)
	case v.death > 0 && elapsed >= v.death:
		a.consumeMark(f, false)
		v.bleed = native.BleedSeries{}
		f.gains.stun = 0
	case a.delay > 0 && elapsed >= a.delay:
		f.heavyStun(a.owner)
	case f.now+timeEpsilon >= a.expires || f.now+timeEpsilon >= f.seconds:
		v.active = false
		a.next = 0
	default:
		a.planMark(f)
	}
}
func (a *actionSeries) consumeMark(f *fight, stunned bool) {
	v := &a.reaction.blood
	if !v.active {
		return
	}
	v.active = false
	a.expires, a.owner.ready, a.next = f.now, f.now, 0
	threshold := f.gains.threshold
	if !stunned && (threshold <= 0 || v.loss+timeEpsilon < threshold*a.root("hunters_mark_%_of_max_threshold_to_trigger_explosion_on_death")/100) {
		return
	}
	fraction := min(1, v.loss/math.Max(1, threshold))
	f.gems.add("BloodMarkExplosions", 1)
	if s := f.gems.stats; s != nil {
		s["BloodMarkAreaBonusPct"] = max(s["BloodMarkAreaBonusPct"], fraction*a.child("hunters_mark_explosion_area_of_effect_+%_final_from_buildup"))
	}
	a.reaction.events++
	a.attack(f, 0, f.now, 1+fraction*a.child("hunters_mark_buildup_%_as_explosion_damage_+%_final")/100)
}
