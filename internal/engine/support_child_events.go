package engine

import "github.com/Hecatoncheir/pob2_engine/internal/domain/native"

// Проверяем условие до того, как текущий удар сможет поджечь цель.
// У самой атаки поддержки нет списка дочерних срабатываний.
func (f *fight) burnBeforeHit(g *damageGroup) float64 {
	if len(g.triggerGroup().children) == 0 || !f.hazards.trackIgnition {
		return 0
	}
	return f.hazards.ignition(f.now)
}

func (f *fight) childHits(g *damageGroup, ignited, bleedChance float64) {
	if len(g.triggerGroup().children) == 0 {
		return
	}
	hits := g.damage.ExpectedHits()
	if slam := g.triggerGroup().support.slam; slam != nil {
		slam.place(f, hits)
	}
	for _, v := range g.triggerGroup().children {
		switch v.event {
		case onManaCrit:
			v.trigger(f, hits*g.damage.Stats["CritChance"]/100)
		case onPinnedHit:
			if v.pinned {
				v.trigger(f, hits)
				v.pinned = v.casts == 0
			}
		case onAttackHit:
			v.trigger(f, hits)
		case onIgnitedHit:
			v.trigger(f, hits*ignited)
		case onBleedApplied:
			v.trigger(f, g.damage.ExpectedBleeds(bleedChance))
		}
	}
}

func (f *fight) childArmour(g *damageGroup, event supportEvent) {
	for _, v := range g.triggerGroup().children {
		if v.event == event {
			v.trigger(f, 1)
		}
	}
}

func (v *childAttack) trigger(f *fight, attempts float64) {
	v.tryLaunch(f, attempts*v.chance)
}
func (v *childAttack) tryLaunch(f *fight, attempts float64) {
	if attempts <= 0 {
		return
	}
	stats := v.hit.damage.Stats
	limited := stats["StoredUses"] > 0
	if limited {
		v.stock.refill(f.now, stats)
		if v.stock.stock == 0 {
			return
		}
	}
	count := int(v.credit.take(attempts))
	if limited {
		count = min(count, v.stock.stock)
	}
	for range count {
		if limited {
			v.stock.take(f.now, stats)
		}
		v.cast(f)
	}
}

func (v *childAttack) cast(f *fight) {
	v.casts++
	if v.delay == 0 {
		f.extraStrike(v.hit, v.flare(f))
	} else if f.now+v.delay <= f.seconds+timeEpsilon {
		f.queueAttack(scheduledAttack{hit: v.hit, at: f.now + v.delay, factor: 1})
	}
}

func (f *fight) recordBurn(d native.SkillDamage, prior float64) {
	if !f.hazards.active && !f.hazards.trackIgnition && f.oil.owner == nil {
		return
	}
	if d.IgniteBase() <= 0 {
		return
	}
	chance, duration := d.IgniteWindow(prior)
	if chance > 0 && duration > 0 {
		f.hazards.burns = append(f.hazards.burns, burnWindow{f.now + duration, chance})
		if f.oil.covered(f.now) && f.oil.spark.take(chance) > 0 {
			f.igniteOil()
		}
	}
}
