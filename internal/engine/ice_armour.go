package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Интервал ударов задан относительно начала боя. Команда между двумя
// ударами не сдвигает очередное попадание и не удваивает эффект.
type iceArmour struct {
	start, end, next, duration, interval                       float64
	hit, prevented, retaliation, life, remaining, taken, count float64
	order                                                      *actorHit
}

func newIceArmour(m build.Model, c *creature, g *damageGroup) *iceArmour {
	v := c.profile.Command
	base := (v.Value(c.level, "spell_minimum_added_cold_damage") + v.Value(c.level, "spell_maximum_added_cold_damage")) / 2
	cold := g.damage.Mods.Resolve("MinionDamage", nil).Apply(base, modifier.Exact) * c.more
	life := configured(m, "alliedMinionLife", configured(m, "minionLifeBase", math.Inf(1)))
	return &iceArmour{order: c.order.actor, duration: v.Stats["base_skill_effect_duration"] / 1000,
		interval: configured(m, "minionHitInterval", configured(m, "incomingInterval", 0)), hit: configured(m, "minionHitSize", 0),
		life: life, remaining: life, taken: 1 + v.Stats["rime_damage_taken_+%_final"]/100,
		retaliation: cold * max(0, 1-g.damage.Target.Resist["Cold"]/100)}
}

func (a *iceArmour) begin(at, stop float64) {
	if a == nil {
		return
	}
	a.start = at
	a.end = min(stop, at+a.duration)
	if a.interval > 0 {
		a.next = max(a.interval, math.Ceil((at-timeEpsilon)/a.interval)*a.interval)
	}
}

func (a *iceArmour) hits(now float64) {
	if a == nil || a.next <= 0 || a.hit <= 0 {
		return
	}
	for a.next <= now+timeEpsilon && a.next < a.end-timeEpsilon && a.remaining > 0 {
		a.prevented += a.hit * (1 - a.taken)
		a.remaining = max(0, a.remaining-a.hit*a.taken)
		a.order.coldTotal += a.retaliation
		a.count++
		a.next += a.interval
	}
}

func (a *iceArmour) consume(at float64) bool {
	if a == nil || at < a.start || at >= a.end || a.remaining <= 0 {
		return false
	}
	a.end = at
	return true
}

func (a *iceArmour) report(s map[string]float64, key string) {
	s[key+"IceArmourRetaliations"] = a.count
	s[key+"IceArmourPrevented"] = a.prevented
	s[key+"IceArmourColdDamage"] = a.order.coldTotal
	if !math.IsInf(a.life, 1) {
		s[key+"IceArmourLifeLeft"] = a.remaining
	}
}
