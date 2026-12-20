package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func (f *fight) effectWindow(kind string, start, end, chance float64) {
	end = min(end, f.seconds)
	if f.skipLog || start >= end || chance <= 0 {
		return
	}
	if len(f.log.Effects) >= eventDisplayLimit {
		f.log.EffectsOmitted++
		return
	}
	f.log.Effects = append(f.log.Effects, calculation.CombatEffect{
		Kind: kind, Start: start, End: end, Chance: chance,
	})
}

// Досрочное снятие завершает также перекрывающиеся внешние заморозки.
func (f *fight) endEffect(kind string) {
	for i := len(f.log.Effects) - 1; i >= 0; i-- {
		e := &f.log.Effects[i]
		if e.Kind != kind {
			continue
		}
		if e.End <= f.now {
			break
		}
		e.End = f.now
	}
}

func (f *fight) logHitEffects(d native.SkillDamage, prior float64, frozen bool) {
	if f.skipLog {
		return
	}
	if frozen {
		f.effectWindow("freeze", f.now, f.frost.until, 1)
	}
	if d.IgniteBase() > 0 {
		chance, duration := d.IgniteWindow(prior)
		f.effectWindow("ignite", f.now, f.now+duration, chance)
	}
	if d.ShockBase() > 0 {
		chance, duration := d.ShockWindow()
		f.effectWindow("shock", f.now, f.now+duration, chance)
	}
}

func (f *fight) electricHit(g *damageGroup, d native.SkillDamage, multiplier float64, uses int) {
	if multiplier == 0 && f.conductiveTarget() && !d.Mods.Resolve("CannotElectrocute", nil).Known {
		multiplier = d.Mods.Resolve("ElectrocuteBuildup", nil).Apply(1, modifier.Exact)
	}
	v := &f.hazards.electric
	before := v.count
	v.hit(f.now, d, multiplier*f.markBuildup(), uses)
	if v.count > before {
		f.attachGroundingRod(g)
		f.removeRod()
		f.popVoltage()
		f.gainFury(g, "Electrocute")
		f.effectWindow("electrocute", f.now, v.expires, 1)
		f.immobiliseBreak(g, false)
	}
}

func (f *fight) consumeElectric() {
	v := &f.hazards.electric
	previous := v.expires
	v.tryConsume(f.now)
	if v.expires < previous {
		f.endEffect("electrocute")
	}
}
