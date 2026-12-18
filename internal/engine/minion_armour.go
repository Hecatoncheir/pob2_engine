package engine

import (
	"math"
	"sort"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// Приспешники не дают герою зарядов и не меняют его ротацию. Сначала
// запоминаем только смены защиты цели, затем считаем атаки приспешников.
type armourFrame struct {
	effects          native.ArmourEffects
	at, left         float64
	broken, sundered bool
}

type armourHistory []armourFrame

func (a *armourEvents) record(at float64) {
	if !a.trackMinions {
		return
	}
	frame := armourFrame{a.effects, at, a.left, a.broken, a.sundered}
	if n := len(a.history); n > 0 {
		last := a.history[n-1]
		if last.at == at {
			a.history[n-1] = frame
			return
		}
		if last.effects == a.effects && last.left == a.left && last.broken == a.broken && last.sundered == a.sundered {
			return
		}
	}
	a.history = append(a.history, frame)
}

func (h armourHistory) next(at float64) int {
	return sort.Search(len(h), func(i int) bool { return h[i].at > at+1e-9 })
}

func (g *damageGroup) targetAt(at float64) native.Target {
	t := g.damage.Target
	if g.minions == nil {
		return t
	}
	h := g.minions.history
	if i := h.next(at); i > 0 {
		v := h[i-1]
		t.Armour, t.BrokenArmour, t.SunderedArmour = v.left, v.broken, v.sundered
		t.BreakEffects = v.effects
	}
	return t
}

// Броня постоянна внутри интервала. На границе используется новое состояние.
func (g *damageGroup) intervals(start, end float64, visit func(native.Target, float64, float64)) {
	t := g.targetAt(start)
	if g.minions != nil {
		h := g.minions.history
		for _, v := range h[h.next(start):] {
			if v.at >= end {
				break
			}
			visit(t, start, v.at)
			start = v.at
			t.Armour, t.BrokenArmour, t.SunderedArmour = v.left, v.broken, v.sundered
			t.BreakEffects = v.effects
		}
	}
	visit(t, start, end)
}

type minionDamage struct{ hits, bonus, chaos, fire, cold float64 }

func (d *minionDamage) add(t native.Target, physical, fire float64) {
	d.hits += physical + fire
	d.fire += fire
	d.bonus += (physical*t.PhysicalTakenPct() + fire*t.BreakTakenPct("Fire")) / 100
}

func (g *damageGroup) minionHit(t native.Target, factor float64) float64 {
	s := g.damage.Stats
	return t.PhysicalHit(s["MinionAverageDamage"]*factor, s["MinionCritChance"], s["MinionCritBonus"])
}

// Для постоянных приспешников обычные атаки распределены равномерно.
// Командная атака занимает место одной обычной и рассчитывается отдельно.
func (g *damageGroup) basicMinionDPS(seconds, end, replaced float64) minionDamage {
	var d minionDamage
	s := g.damage.Stats
	rate := s["MinionAttackRate"] * s["MinionCount"]
	if seconds <= 0 || end <= 0 || g.ordinaryDamage() == 0 {
		return d
	}
	if g.pack != nil {
		return g.pack.damage(g, seconds, end, replaced)
	}
	if g.presence != nil {
		active := g.presence.duration(0, end)
		if start := s["MinionUndyingStart"]; start > 0 && start < end {
			active += g.presence.duration(start, end) * g.bonus("LastGaspSpeed") / 100
		}
		weight := max(0, s["MinionWeight"]*s["MinionAttackRate"]-replaced/end)
		d.gainChaos(g, active*weight/seconds)
	}
	if g.minions == nil {
		d.add(g.damage.Target, max(0, s["MinionDPS"]*(end+g.lastGaspBonus(0, end))-g.minionHit(g.damage.Target, 1)*replaced)*g.offeringWeight(0, end)/seconds, 0)
		return d
	}
	rate = max(0, rate-replaced/end)
	g.intervals(0, end, func(t native.Target, from, to float64) {
		d.add(t, g.minionHit(t, 1)*rate*(to-from+g.lastGaspBonus(from, to))*g.offeringWeight(from, to)/seconds, 0)
	})
	return d
}

type summonWindow struct {
	start, hits, weight, count float64
}

func (g *damageGroup) countWave(w summonWindow, seconds float64) {
	rate := g.damage.Stats["MinionAttackRate"]
	if w.hits <= 0 || rate <= 0 {
		return
	}
	if g.presence != nil {
		hits := g.presence.count(w, rate)
		g.summoned.gainChaos(g, hits*w.weight/seconds)
	}
	// Число попаданий считаем между сменами брони, без цикла по всем
	// атакам. На самой границе удар проходит по новому состоянию.
	prev := 0.0
	add := func(t native.Target, n float64) {
		damage := g.minionHit(t, 1+w.weight-w.count) + (w.count-1)*g.minionHit(t, 1)
		g.summoned.add(t, (n-prev)*damage/seconds, 0)
		prev = n
	}
	last := w.start + w.hits/rate
	g.intervals(w.start, last, func(t native.Target, _, to float64) {
		n := math.Ceil((to-w.start)*rate-1e-9) - 1
		add(t, max(prev, min(n, w.hits-1)))
	})
	add(g.targetAt(last), w.hits)
}
