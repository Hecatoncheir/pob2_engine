package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const demonAction = "DemonFormPlayer"

type demonState struct {
	owner                             *damageGroup
	start, speed, loss, damage, limit float64
}

func (f *fight) enterDemon(g *damageGroup) {
	a := g.rite
	v := &f.gems.demon
	v.owner = g
	v.start = f.now
	v.speed = a.value("demon_form_grants_cast_speed_+%") + a.demonBonus
	v.loss = a.value("demon_form_life_loss_per_minute_per_stack") / 60
	v.damage = a.value("demon_form_spell_damage_+%_final_per_stack")
	v.limit = 10
	if g.damage.Mods.Resolve("UnlimitedDemonflame", nil).Known {
		v.limit = math.Inf(1)
	}
	f.gems.stats["DemonCastSpeedPct"] = v.speed
	f.gems.stats["DemonLifeLossPerStack"] = v.loss
	f.gems.add("DemonShifts", 1)
	g.ready = f.seconds
	f.forms.current = "Demon"
	f.beginSoak(g)
}

func (f *fight) leaveDemon(at float64) {
	v := &f.gems.demon
	if v.owner == nil {
		return
	}
	v.owner.ready = at + v.owner.damage.Stats["Cooldown"]
	v.owner = nil
	f.forms.current = ""
	f.gems.add("DemonReversions", 1)
}

func (v demonState) stacks(at float64) float64 {
	if v.owner == nil {
		return 0
	}
	return min(v.limit, max(0, math.Floor(at-v.start+timeEpsilon)))
}

// Интеграл ступенчатого расхода. Первую секунду нет ни одной ступени.
func (v demonState) exposure(at float64) float64 {
	age := max(0, at-v.start)
	n := v.stacks(at)
	return n*age - n*(n+1)/2
}

func (f *fight) drainDemon(from, to float64) {
	v := f.gems.demon
	if v.owner == nil || to <= from {
		return
	}
	amount := max(0, v.exposure(to)-v.exposure(from)) * v.loss
	if amount >= f.life.current {
		to = v.untilEmpty(from, to, f.life.current)
		f.leaveDemon(to)
	}
	s := f.gems.stats
	s["DemonSeconds"] += max(0, to-from)
	s["DemonflamePeak"] = max(s["DemonflamePeak"], v.stacks(to))
	s["DemonLifeLost"] += min(amount, f.life.current)
	f.life.spend(min(amount, f.life.current))
}

func (v demonState) untilEmpty(from, to, life float64) float64 {
	if life <= 0 {
		return from
	}
	base := v.exposure(from)
	for range 40 {
		at := (from + to) / 2
		if (v.exposure(at)-base)*v.loss < life {
			from = at
		} else {
			to = at
		}
	}
	return to
}

func (f *fight) demonTime(g *damageGroup, cast float64) float64 {
	v := f.gems.demon
	if v.owner == nil || !clientmeta.IsSpell(g.id) {
		return cast
	}
	pct := g.damage.Mods.Resolve("Speed", modifier.Scope{"spell": true}).Increased
	return cast * max(1, 100+pct) / max(1, 100+pct+v.speed)
}

func (f *fight) demonFactor(g *damageGroup) float64 {
	v := f.gems.demon
	if v.owner == nil || g.minion || !clientmeta.IsSpell(g.id) {
		return 1
	}
	return 1 + v.damage*v.stacks(f.now)/100
}

type formSoak struct {
	end, guardPct, ragePct, duration, amount float64
}

func (f *fight) beginSoak(g *damageGroup) {
	if f.gems.soak.end > f.now {
		f.gems.add("ComposureCancelled", 1)
	}
	f.gems.soak = formSoak{}
	if g.bonus("SoakDurationMS") <= 0 {
		return
	}
	f.gems.soak = formSoak{end: f.now + g.bonus("SoakDurationMS")/1000, guardPct: g.bonus("GuardFromDamage"), ragePct: g.bonus("RageFromDamage"), duration: g.bonus("GuardDurationMS") / 1000}
}

func (f *fight) finishSoak(now float64) {
	v := f.gems.soak
	if v.end <= 0 || v.end > now+timeEpsilon {
		return
	}
	f.gems.soak = formSoak{}
	guard := math.Floor(v.amount * v.guardPct / 100)
	before := f.rage.current
	f.rage.restore(math.Floor(v.amount * v.ragePct / 100))
	f.gems.add("ComposureRage", f.rage.current-before)
	f.gems.add("ComposureGuard", guard)
	f.gems.add("ComposureStored", v.amount)
	if f.defence != nil {
		p := &f.defence.series
		p.hideGuard, p.hideUntil = guard, v.end+v.duration
	}
}

func (f *fight) shiftAction(g *damageGroup) {
	if f.gems.demon.owner != nil {
		if clientmeta.IsSpell(g.id) {
			return
		}
		f.leaveDemon(f.now)
	}
	old := f.forms.current
	f.beginForm(g)
	if old != f.forms.current && f.forms.current != "" {
		f.beginSoak(g)
	}
}
