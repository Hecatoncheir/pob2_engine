package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"slices"
)

type moltenFissure struct {
	owner       *damageGroup
	end, factor float64
}
type forgeAnvil struct {
	owner      *damageGroup
	limit      int
	end, ready float64
}

func (q *terrainAttack) molten(m build.Model, a *attackSeries, r *calculation.Result) {
	q.limit = int(a.part.Value(a.level, "volcanic_fissure_base_maximum_number_of_fissures"))
	q.bonus = 1 + a.part.Value(a.level, "active_skill_aftershock_damage_+%_final")/100
	q.hits = int(configured(m, "fissuresInRange", 1))
	if q.hits > 0 {
		assumption(r, "attack.fissure", "Другое сотрясение пересекает активный разлом. Задайте число разломов, чьи повторные толчки задевают цель. Ветвление не умножает урон по одной цели.")
	}
}
func (g *damageGroup) aftershockFactor() float64 {
	if g.series != nil && g.series.id == volcanicFissure && g.series.terrain != nil {
		return g.series.terrain.bonus
	}
	return 1
}
func (f *fight) createFissure(g *damageGroup, a *attackSeries, factor float64) {
	f.storeFissures(g, factor, 1)
	f.gems.add("FissuresCreated", 1)
	f.gems.add("FissureBranches", a.part.Value(a.level, "number_of_branching_fissures"))
}

// Лимит относится к умению. Вытесняем самые старые разломы того же вида.
func (f *fight) storeFissures(g *damageGroup, factor float64, n int) int {
	b := &f.gems.terrain
	q := g.series.terrain
	b.fissures = slices.DeleteFunc(b.fissures, func(v moltenFissure) bool { return v.end <= f.now })
	live := 0
	for _, v := range b.fissures {
		if v.owner.id == g.id {
			live++
		}
	}
	n = min(n, max(0, q.limit))
	excess := live + n - q.limit
	b.fissures = slices.DeleteFunc(b.fissures, func(v moltenFissure) bool {
		if excess <= 0 || v.owner.id != g.id {
			return false
		}
		excess--
		live--
		return true
	})
	for range n {
		b.fissures = append(b.fissures, moltenFissure{g, f.now + q.seconds, q.bonus * factor})
	}
	return live + n
}

func (f *fight) terrainContact(g *damageGroup) {
	b := &f.gems.terrain
	if v := &b.anvil; v.owner != nil && v.end > f.now && clientmeta.HasTag(g.id, "Strike") {
		v.strike(f)
	}
	if len(b.fissures) == 0 || !clientmeta.HasTag(g.id, "Slam") {
		return
	}
	hits := 0
	for _, v := range b.fissures {
		if v.owner.id == g.id || v.end <= f.now || hits >= v.owner.series.terrain.hits {
			continue
		}
		if v.owner.series.id == moltenCrashAction {
			f.followupHit(v.owner, v.owner.series.follow.normal, v.factor)
		} else {
			f.extraStrike(v.owner, v.factor)
		}
		v.owner.aftershocks++
		f.gems.add("FissureAftershocks", 1)
		hits++
	}
}

func (q *terrainAttack) anvilSetup(m build.Model, g *damageGroup, a *attackSeries, r *calculation.Result) {
	child := clientmeta.Actions(g.id)[0].Linked[0]
	q.anvil = child
	q.delay = a.part.Value(a.level, "skill_unscalable_fall_time_ms") / 1000
	q.limit = int(child.Parts[0].Value(a.level, "anvil_hit_limit") + child.QualityBonus(g.gemQuality(m), "anvil_hit_limit"))
	g.damage.Stats["AnvilHitLimit"] = float64(q.limit)
	q.seconds = sequenceDuration(g, child.Parts[0], a.level)
	q.ignite = m.Config["anvilIgnited"].Value == "true"
	q.targetAnvil = m.Config["strikeAnvil"].Value == "true"
	q.distance = configured(m, "anvilKnockback", 0)
	a.follow = &followup{normal: g.areaFollowup(child.Parts[1])}
	assumption(r, "attack.anvil", "После приземления наковальни удары с тегом Strike могут задевать её вместе с противником. Это включается в условиях боя. Дальность отбрасывания и поджог задаются для наковальни отдельно.")
}
func (f *fight) dropAnvil(e scheduledAttack) {
	g := e.hit
	q := g.series.terrain
	f.extraStrike(g, e.factor)
	f.gems.terrain.anvil = forgeAnvil{owner: g, end: f.now + q.seconds, limit: q.limit}
	f.gems.add("AnvilsLanded", 1)
}
func (v *forgeAnvil) strike(f *fight) {
	g := v.owner
	a := g.series
	q := a.terrain
	if !q.targetAnvil || v.limit <= 0 || v.ready > f.now+timeEpsilon {
		return
	}
	v.limit--
	root, p := q.anvil.Parts[0], q.anvil.Parts[1]
	gained := min(10-f.gems.forge.stacks, root.Value(a.level, "anvil_grants_X_forged_in_flame_on_strike_hit"))
	f.gems.forge.stacks += gained
	f.gems.add("ForgedInFlameGained", gained)
	v.ready = f.now + p.Value(a.level, "anvil_shockwave_cooldown_ms")/1000
	f.gems.stats["AnvilWaveAreaPct"] = q.distance * 10 * p.Value(a.level, "anvil_area_of_effect_+%_final_per_1_unit_of_knockback")
	hit := a.follow.normal
	if q.ignite {
		// В отличие от глобального усиления на сотрясения, эта прибавка берётся только от физической базы.
		hit.temporaryFire = p.Value(a.level, "anvil_physical_damage_%_as_fire_if_ignited")
	}
	f.followupHit(g, hit, 1)
	f.gems.add("AnvilWaves", 1)
}

func (f *fight) breakByIgnite(g *damageGroup, dps, duration float64) {
	pct := g.damage.Stats["BreakFromIgnitePct"]
	if pct <= 0 || f.armour == nil {
		return
	}
	loss := dps * duration * pct / 100 * g.armour.mult
	f.gems.add("ArmourBreakFromIgnite", loss)
	f.applyBreak(g, loss)
}
