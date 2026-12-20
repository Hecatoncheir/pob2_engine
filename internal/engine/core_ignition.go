package engine

import "github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"

// Скелеты, принесённые в жертву вместо трупа, не становятся запасными
// трупами. Для ритуала сэкономленный труп занят до завершения действия.
func (f *fight) savedCorpses(g *damageGroup, count int) int {
	n := min(count, f.gems.corpses)
	chance := min(100, max(0, g.bonus("PreserveCorpse")))
	if chance == 0 || n <= 0 {
		return 0
	}
	saved := g.corpseCredit.take(float64(n) * chance / 100)
	f.gems.add("CorpsesPreserved", saved)
	return int(saved)
}

func (f *fight) approachCore(g *damageGroup) {
	s := g.damage.Stats
	delay := s["CoreApproachSeconds"]
	if s["CoreAuraBase"] <= 0 || delay >= s["CoreSeconds"] || f.now+delay >= f.seconds {
		return
	}
	t := &f.gems
	t.track, t.burns.enabled, t.burns.timed = true, true, true
	if delay <= timeEpsilon {
		f.coreIgnition(g)
		return
	}
	f.queueAttack(scheduledAttack{at: f.now + delay, event: func(f *fight) { f.coreIgnition(g) }})
}

// Это поджог без попадания. У ауры собственный базовый диапазон,
// поэтому не переносим критический удар и добавки к урону взрыва.
func (f *fight) coreIgnition(g *damageGroup) {
	t := &f.gems
	t.burns.advance(f.now)
	if t.blocksIgnition(g, f.now) {
		return
	}
	d := g.damage
	value := d.Mods.Resolve("Damage", modifier.Scope{"fire": true, "area": true, "elemental": true}).Apply(d.Stats["CoreAuraBase"], modifier.Exact)
	d.Stats = map[string]float64{"FireAverage": value, "HitChance": 100}
	d.Target.Chance = map[string]float64{"Ignite": 100}
	d.Target.HitsPerUse = 1
	_, duration := d.IgniteWindow(0)
	dps := d.IgnitePotency(0)
	if duration <= 0 || dps <= 0 {
		return
	}
	t.add("VolatileCoreIgnites", 1)
	if t.igniteUntil <= f.now || t.igniteDPS <= dps {
		t.igniteDPS, t.igniteUntil, t.igniteDuration = dps, f.now+duration, duration
	}
	f.recordIgnition(g, dps, dps, duration)
}
