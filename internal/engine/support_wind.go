package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// KeywordPopups, WindBlades, клиент 27398086. Накопленное значение
// рассчитано до брони, на нём нельзя повторно применить усиления героя.
type windStacks struct {
	owner              *childAttack
	damage             []float64
	landed             remainder
	expires, activated float64
	observers          []*childAttack
}

func (p *rotationPlan) prepareWinds(r *calculation.Result, g *damageGroup) {
	w := &p.fight.rewards.wind
	for _, v := range g.children {
		if v.windChance > 0 {
			w.observers = append(w.observers, v)
		}
	}
	disk := p.fight.winds != nil && g.damage.Stats["RendingDashHits"] > 0
	if !disk && g.bonus("WindOnHit") <= 0 || w.owner != nil {
		return
	}
	d := native.SkillDamage{Target: singleTarget(g.damage.Target), Stats: map[string]float64{"HitChance": 100, "AverageDamage": 1, "PhysicalAverage": 1}}
	w.owner = &childAttack{event: onWindActivation, hit: &damageGroup{index: g.index, id: "WindBlades", automatic: true, grantedAttack: true, damage: d}}
	g.children = append(g.children, w.owner)
	assumption(r, "support.wind", "Ветряные клинки накапливают физический урон одной цели. Урон срабатывания относится к первой группе с этой поддержкой. Оставшиеся после конца боя клинки не наносят урон.")
}

func (w *windStacks) add(f *fight, g *damageGroup, hits float64) {
	if w.owner == nil || len(w.damage) >= 10 || g.damage.Stats["RendingDashHits"] > 0 {
		return
	}
	n := int(w.landed.take(g.bonus("WindOnHit") * hits))
	if n <= 0 {
		return
	}
	for range min(n, 10-len(w.damage)) {
		w.damage = append(w.damage, .2*g.damage.Stats["PhysicalAverage"])
	}
	w.expires = f.now + 2
}

func (w *windStacks) release(f *fight) {
	if len(w.damage) == 0 || w.expires > f.now+timeEpsilon {
		return
	}
	w.activate(f, 0)
}

func (w *windStacks) activate(f *fight, more float64) int {
	if len(w.damage) == 0 {
		return 0
	}
	g := w.owner.hit
	for _, value := range w.damage {
		value *= 1 + more/100
		if g.strikes == 0 {
			g.firstHit = f.now
		}
		g.lastHit = f.now
		g.strikes++
		g.weight += value
		f.recordStrike(g, value)
		d := f.againstArmour(g).Scaled(value)
		g.armour.record(d, f.seconds)
	}
	n := float64(len(w.damage))
	w.activated += n
	w.owner.casts += n
	w.damage = w.damage[:0]
	for _, v := range w.observers {
		v.tryLaunch(f, n*v.windChance)
	}
	return int(n)
}
