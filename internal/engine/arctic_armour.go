package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

const arcticID = "Metadata/Items/Gems/SkillGemArcticArmour"

type barrier struct {
	group                                              *damageGroup
	stages, limit, period, nextGain, nextHit, interval float64
}

func arcticProperties(r *calculation.Result, gem build.Gem, source string) {
	a := clientmeta.Actions(gem.ID)[0].Root
	p := a.Parts[0]
	v := p.Values[gem.Level]
	key := "maximum_number_of_arctic_armour_stationary_stacks"
	limit := v[key] + math.Floor(a.Quality[key]*float64(gem.Quality)/1000)
	period := v["base_active_skill_buff_stack_gain_frequency_ms"] / 1000
	if limit <= 0 || period <= 0 {
		warn(r, source, "Неизвестны стадии ледяной брони этого уровня.")
		return
	}
	r.Stats["ArcticStageLimit"] = limit
	r.Stats["ArcticStageSeconds"] = period
	r.Stats["FreezeMultiplier"] = 1 + p.Stats["active_skill_hit_damage_freeze_multiplier_+%_final"]/100
}

func finishArctic(r *calculation.Result, element string) {
	if element != "cold" || r.Stats["ArcticStageLimit"] <= 0 {
		return
	}
	scope := native.HitScope("spell", element)
	s := r.Stats
	s["FreezeMultiplier"] *= r.Modifiers.Resolve("FreezeBuildup", nil).Apply(1, modifier.Exact)
	s["CritChance"], s["CritBonus"] = native.CriticalStats(r.Modifiers, scope)
	mean := (r.Modifiers.Resolve("DamageMin", scope).Base + r.Modifiers.Resolve("DamageMax", scope).Base) / 2
	s["ColdAverage"] = r.Modifiers.Resolve("Damage", scope).Apply(mean, modifier.Exact) * (rules.Number("critical_factor", s["CritChance"], s["CritBonus"]))
	s["AverageDamage"] = s["ColdAverage"]
}

func (p *rotationPlan) prepareBarrier(m build.Model, r *calculation.Result, g *damageGroup) {
	if !spiritAvailable(r, g.index) {
		return
	}
	if p.fight.ice.group != nil {
		warn(r, "rotation.arctic", "Уже действует другая ледяная броня.")
		return
	}
	s := g.damage.Stats
	period := s["ArcticStageSeconds"]
	limit := s["ArcticStageLimit"]
	v := barrier{group: g, limit: limit, period: period, nextGain: period, stages: min(limit, configured(m, "arcticInitialStages", 0))}
	if rate := configured(m, "meleeHitsPerSecond", 0); rate > 0 {
		v.interval = 1 / rate
		v.nextHit = v.interval
	} else {
		diagnostic(r, "info", "rotation.arctic", "Входящие попадания ближнего боя не заданы. Броня набирает стадии, урон ответных взрывов равен нулю.")
	}
	g.damage.Target.HitsPerUse = 1
	g.automatic = true
	r.Stats["ArcticStageSeconds"], r.Stats["ArcticStageLimit"] = period, limit
	r.Stats["ArcticExplosionDamage"] = s["ColdAverage"]
	p.fight.ice = v
}

func (b *barrier) boundary(next float64) float64 {
	if b.group == nil {
		return next
	}
	if b.interval > 0 {
		next = min(next, b.nextHit)
	}
	return min(next, b.nextGain)
}

func (b *barrier) tick(f *fight) {
	if b.group == nil {
		return
	}
	if f.now+1e-9 >= b.nextGain {
		b.stages = min(b.limit, b.stages+1)
		b.nextGain += b.period
	}
	if b.interval == 0 || f.now+1e-9 < b.nextHit {
		return
	}
	b.nextHit += b.interval
	if b.stages < 1 || b.group.ready > f.now+1e-9 {
		return
	}
	b.stages--
	b.group.ready = f.now + b.group.damage.Stats["Cooldown"]
	b.group.uses++
	f.strikeOnce(b.group, 1)
}
