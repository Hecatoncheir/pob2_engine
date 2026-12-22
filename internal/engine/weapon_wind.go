package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type windStorm struct {
	owner  *damageGroup
	stages int
	until  float64
}

func (f *fight) createWind(g *damageGroup, a *attackSeries, factor float64) {
	if a.follow == nil {
		return
	}
	stages := 1
	limit := int(a.other.Stats["sandstorm_swipe_max_stages"])
	if w := f.gems.whirlwind; w != nil && w.owner == g && f.now < w.until {
		stages = min(limit, w.stages+1)
	}
	if a.id == "WhirlwindLancePlayer" && f.chargeSpear(g) {
		stages = limit + 1
	}
	until := f.now + sequenceDuration(g, a.other, a.level)
	if until == f.now {
		until = f.seconds + timeEpsilon
	}
	f.gems.whirlwind = &windStorm{g, stages, until}
	f.gems.add("WhirlwindsCreated", 1)
	if a.sequence.collapse == 0 || int(g.uses)%a.sequence.collapse != 0 {
		return
	}
	f.gems.whirlwind = nil
	f.gems.add("WhirlwindCollapses", 1)
	bonus := a.other.Stats["sandstorm_swipe_storm_damage_+%_final_per_stage"] + g.damage.Stats["WindMorePerStage"]
	f.followupHit(g, a.follow.normal, factor*(1+float64(stages)*bonus/100))
}

func (f *fight) twister(g *damageGroup, a *attackSeries, factor float64) {
	count := 1 + int(a.extraObject.take(g.damage.Stats["ExtraTwisterChance"]/100))
	if w := f.gems.whirlwind; w != nil && w.until > f.now {
		f.gems.whirlwind = nil
		count += w.stages
		factor *= 1 + float64(w.stages)*a.part.Stats["twister_damage_+%_final_per_whirling_slash_stage"]/100
		f.gems.add("WhirlwindsConsumed", 1)
	}
	length := min(sequenceDuration(g, a.part, a.level), a.sequence.contact)
	step := a.part.Stats["twister_hit_interval_ms"] / 1000
	if step <= 0 || length <= 0 {
		return
	}
	for range count {
		f.strikeOnce(g, factor)
		for at := step; at < length-timeEpsilon && f.now+at <= f.seconds+timeEpsilon; at += step {
			f.queueAttack(scheduledAttack{hit: g, at: f.now + at, factor: factor})
		}
	}
	f.gems.add("TwistersCreated", float64(count))
}

func (q *weaponSequence) prepareKnives(g *damageGroup, a *attackSeries, r *calculation.Result) {
	if g.blades == nil {
		return
	}
	n := a.part.Value(a.level, "base_number_of_projectiles") + g.bonus("ExtraProjectiles") + a.knives
	if len(g.blades.hands) > 1 {
		n *= 1 + a.part.Value(a.level, "active_skill_projectile_count_+%_final_while_dual_wielding")/100
	}
	q.hits = int(math.Floor(n))
	g.damage.Stats["KnivesPerUse"] = float64(q.hits)
	g.damage.Target.HitsPerUse = min(g.damage.Target.HitsPerUse, float64(q.hits))
	for _, hands := range [][]native.SkillDamage{g.blades.hands, g.blades.ambush} {
		for i := range hands {
			hands[i].Target.HitsPerUse = g.damage.Target.HitsPerUse
		}
	}
	assumption(r, "attack.knives", "Число ножей, попавших в основную цель, задано условием попаданий за применение и ограничено количеством снарядов.")
	if a.id == "EtherealKnivesPlayer" && g.blades.fromStealth {
		warn(r, "attack.knives", "Для призрачных ножей из скрытности не рассчитана величина отдельного пронзания.")
	}
}

func (b *bladeSeries) extract(f *fight, g *damageGroup, hands []native.SkillDamage, factor float64) {
	q := g.series.sequence
	b.hit(f, g, hands[:1], factor)
	b.hit(f, g, hands[len(hands)-1:], factor)
	if f.gems.night.engulf.until > f.now {
		if q.landed.take(2*g.damage.ExpectedHits()) >= 1 {
			f.explodeDarkness(false)
			q.engulfed = false
		}
		return
	}
	if !q.engulfed || b.linked <= 0 || q.landed.take(2*g.damage.ExpectedHits()) < 1 {
		return
	}
	q.engulfed = false
	b.secondary++
	f.gems.add("ShadowExtractionBackstabs", 1)
	b.hit(f, g, hands[:1], b.linked*factor)
}
