package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

type sunderingBlast struct {
	ailment int
	inRange bool
}

func sunderingStats(r *calculation.Result, g build.Gem, source, id string) {
	a := clientmeta.Actions(g.ID)[0].Root
	const radius = "active_skill_base_area_of_effect_radius"
	s := r.Stats
	s["BaseSkillRadius"] = a.Parts[0].Value(g.Level, radius)
	s["SunderingExplosionLimit"] = a.Parts[0].Value(g.Level, "elemental_sundering_number_of_explosion_allowed")
	for _, part := range a.Parts {
		if part.ID != id {
			continue
		}
		s["BaseSecondaryRadius"] = part.Value(g.Level, radius)
		if part.Has("active_skill_never_freeze_shock_ignite") {
			for _, name := range []string{"CannotFreeze", "CannotShock", "CannotIgnite"} {
				r.Modifiers.Add(name, modifier.Base, 1, source)
			}
			s["CannotFreeze"] = 1
		}
		break
	}
	warn(r, source, "Показан взрыв выбранной стихии при поглощении соответствующего состояния с основной цели в радиусе импульса. Союзники, трупы, соседние враги и одновременные взрывы других стихий пока не учитываются.")
}

func (g *damageGroup) prepareSundering(m build.Model, choice clientmeta.Attack, a *attackSeries) {
	ailment := map[string]int{"cold": consumableFreeze, "fire": consumableIgnite, "lightning": consumableShock}[choice.Element]
	reach := g.damage.Stats["SkillRadius"] / 10
	a.sundering = sunderingBlast{ailment: ailment, inRange: configured(m, "enemyDistance", 0) <= reach+timeEpsilon}
	g.damage.Target.HitsPerUse = 1
	if ailment == consumableShock {
		g.damage.Target.Shocked = false
	}
	g.series = a
}

func (f *fight) sunderingStrike(g *damageGroup, factor float64) {
	blast := g.series.sundering
	if !blast.inRange || !f.ailmentsToConsume()[blast.ailment] {
		return
	}
	f.consumeAilment(blast.ailment)
	f.gems.add("SunderingExplosions", 1)
	f.strikeOnce(g, factor)
}
