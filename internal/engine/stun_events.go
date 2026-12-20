package engine

import (
	"fmt"

	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func (g *damageGroup) isMelee() bool {
	return g.id == chariotAction || clientmeta.HasTag(g.id, "Melee")
}

func (g *damageGroup) meleeStunSource() bool {
	return !g.minion && g.isMelee() && (g.id == chariotAction || clientmeta.HasTag(g.id, "Attack"))
}

// Источник может стоять в списке после метакамня. Проверяем весь план.
func (p *rotationPlan) checkStunEnergy(r *calculation.Result) {
	for _, b := range p.fight.banks {
		if b.override || b.manualLight || b.manualHeavy || b.profile.Heavy+b.profile.Stun == 0 {
			continue
		}
		source := fmt.Sprintf("gem.%d.trigger", b.index)
		if p.hasStunSource() {
			assumption(r, source, "Энергия поступает при гарантированном лёгком оглушении или достижении порога тяжёлого оглушения в ближнем бою. Случайные лёгкие оглушения можно задать частотой.")
		} else {
			missing(r, source, "Укажите частоту оглушений в ближнем бою или задайте порог тяжёлого оглушения для атаки ближнего боя.")
		}
	}
}

func (p *rotationPlan) hasStunSource() bool {
	for _, g := range p.groups {
		if g.meleeStunSource() && (g.damage.Stats["AlwaysLightStun"] > 0 || p.fight.gains.threshold > 0 || g.swordStunSource()) {
			return true
		}
	}
	return false
}

func (f *fight) stunOnHit(g *damageGroup) {
	s := g.damage.Stats
	if s["CannotStun"] > 0 || s["CanPin"] > 0 {
		return
	}
	g.mountedStun += f.mounted.bonus(f.now)
	if f.sandScourCrush(g) {
		return
	}
	if f.gains.threshold > 0 && f.reachedHeavyStun(g) {
		return
	}
	if s["AlwaysLightStun"] == 0 || f.gains.lightImmune {
		return
	}
	hits := g.damage.ExpectedHits()
	f.gems.add("EnemyLightStuns", hits)
	if g.kinetic != nil {
		f.gems.add("KineticLightStuns", hits)
	}
	f.meleeStunEnergy(g, hits, 0)
}

func (f *fight) meleeStunEnergy(g *damageGroup, light, heavy float64) {
	if len(f.banks) == 0 || !g.meleeStunSource() {
		return
	}
	for _, b := range f.banks {
		if b.override {
			continue
		}
		gain := 0.0
		if !b.manualLight {
			gain += b.profile.Stun * light
		}
		if !b.manualHeavy {
			gain += b.profile.Heavy * heavy
		}
		if gain > 0 && b.power > 0 {
			f.charge(b, b.power*gain)
		}
	}
}

func (f *fight) reachedHeavyStun(g *damageGroup) bool {
	if f.forgeHit(g) {
		return true
	}
	before := f.gains.stuns
	f.buildStun(g)
	if f.gains.stuns <= before {
		return false
	}
	f.meleeStunEnergy(g, 0, 1)
	return true
}
