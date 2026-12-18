package engine

import (
	"maps"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func (f *fight) canBypassArrows(g *damageGroup) bool {
	return g.sequence != nil && g.sequence.kind == "arrows" && g.ready > f.now+timeEpsilon && g.bonus("NoChargeSpend") == 0 && f.charges.pools[frenzy].current >= 1
}
func (f *fight) payReaction(g *damageGroup) {
	a := g.sequence
	if a == nil {
		return
	}
	if f.canBypassArrows(g) {
		f.charges.consume(g, frenzy, 1)
		f.gems.add("IceArrowCooldownSkips", 1)
	}
	if a.kind == "ancestral" {
		n := f.charges.pools[endurance].current
		a.committed = 0
		if n >= 1 {
			a.committed = f.charges.consume(g, endurance, n)
			f.gems.add("AncestralChargesSpent", a.committed)
		}
	}
}
func (f *fight) kaomBoost(g *damageGroup) bool {
	if !kaomAttack(g.id) {
		return false
	}
	for _, a := range f.chainState.active {
		if a.kind == "ancestral" && a.expires > f.now {
			return true
		}
	}
	return false
}
func kaomAttack(id string) bool {
	return clientmeta.HasTag(id, "Melee") && (clientmeta.HasTag(id, "Strike") || clientmeta.HasTag(id, "Slam"))
}
func tippedArrows(id string) bool {
	return clientmeta.HasTag(id, "Barrageable") && !clientmeta.HasTag(id, "Sustained") && (clientmeta.HasTag(id, "Bow") || clientmeta.HasTag(id, "Spear") && clientmeta.HasTag(id, "Projectile"))
}
func (a *actionSeries) empowerReaction(g *damageGroup) {
	switch a.kind {
	case "arrows":
		if tippedArrows(g.id) && a.exert(g) {
			g.shiftPhysical(1, a.root("shearing_bolts_non_skill_base_physical_damage_%_to_convert_to_cold"))
		}
	case "ancestral":
		if kaomAttack(g.id) {
			g.shiftPhysical(2, a.root("ancestral_cry_non_skill_physical_to_fire_convert_%"))
		}
	}
}

// Преобразуем только физическую часть, оставшуюся после собственного
// преобразования умения. Множители типа урона не должны сработать дважды.
func (g *damageGroup) shiftPhysical(element int, pct float64) {
	s := g.damage.Stats
	moved := s["PhysicalAverage"] * min(1, pct/100)
	if moved <= 0 {
		return
	}
	scale := func(typ string) float64 {
		kind := "melee"
		if clientmeta.HasTag(g.id, "Projectile") {
			kind = "projectileAttack"
		}
		scope := native.HitScope(kind, strings.ToLower(typ))
		scope["area"] = clientmeta.HasTag(g.id, "Area")
		mod := g.damage.Mods.Resolve("Damage", scope)
		return max(0, mod.Apply(1, modifier.Exact)-mod.Apply(0, modifier.Exact))
	}
	added := moved * scale(damageElements[element]) / max(.000001, scale("Physical"))
	s = maps.Clone(s)
	s["PhysicalAverage"] -= moved
	s[damageElements[element]+"Average"] += added
	s["AverageDamage"] += added - moved
	g.damage.Stats = s
	g.support.procs.extra[0] -= moved
	g.support.procs.extra[element] += added
}
func (a *actionSeries) reactionGlory(f *fight, g *damageGroup, prior float64) {
	if a.required <= 0 || f.now < a.expires || g.automatic {
		return
	}
	power := f.charges.enemyPower
	hits := g.damage.ExpectedHits()
	switch a.kind {
	case "apocalypse":
		s := g.damage.Stats
		if s["FireAverage"]+s["ColdAverage"]+s["LightningAverage"] > 0 {
			a.gainGlory(power * hits * a.root("active_skill_generates_mp_%_glory_per_elemental_hit") / 100)
		}
	case "ancestral":
		chance, _ := g.damage.IgniteWindow(prior)
		a.gainGlory(power * chance * g.damage.DirectHits() * a.root("active_skill_generates_mp_%_glory_per_ignite") / 100)
	}
}
