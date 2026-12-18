package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"math"
	"slices"
)

const (
	glacialLance    = "GlacialLancePlayer"
	windSerpent     = "WindSerpentsFuryPlayer"
	stormLance      = "StormLancePlayer"
	shockChain      = "ShockchainArrowPlayer"
	volcanicFissure = "VolcanicFissurePlayer"
	forgeFall       = "MoltenForgeFallPlayer"
	rockBlast       = "MoltenBlastPlayer"
)

type terrainAttack struct {
	spent, chargeNeed, limit, hits, chains int
	seconds, delay, bonus, extra, distance float64
	anvil                                  clientmeta.Action
	ignite, targetAnvil                    bool
	landed                                 remainder
}
type battleTerrain struct {
	lances   []lodgedLance
	fissures []moltenFissure
	anvil    forgeAnvil
	rods     []float64
}

func seriesTerrain(id string) bool {
	switch id {
	case glacialLance, windSerpent, stormLance, shockChain, volcanicFissure, forgeFall, rockBlast:
		return true
	}
	return false
}
func trackWeaponStates(g *damageGroup) bool {
	if g.series == nil {
		return false
	}
	switch g.series.id {
	case shockChain, rockBlast, "SiphoningStrikePlayer", "SpearOfSolarisImpactPlayer":
		return true
	}
	return false
}

func terrainStats(r *calculation.Result, gem build.Gem, source, id string) {
	a := clientmeta.Actions(gem.ID)[0].Root
	p := a.Parts[0]
	val := func(k string) float64 { return p.Value(gem.Level, k) }
	switch id {
	case stormLance:
		r.Stats["StormLanceLimit"] = val("base_number_of_overcharged_spears_allowed") + a.QualityBonus(gem.Quality, "base_number_of_overcharged_spears_allowed")
	case volcanicFissure:
		r.Modifiers.Add("AftershockChance", modifier.Base, a.QualityBonus(gem.Quality, "slam_aftershock_chance_%"), source)
	case glacialLance:
		r.Stats["ColdHitFreezePct"] = val("active_skill_hit_damage_freeze_multiplier_+%_final")
		r.Modifiers.Add("ChillMagnitude", modifier.More, val("active_skill_chill_effect_+%_final"), source)
	case windSerpent:
		r.Stats["WindKnockback"] = val("base_knockback_distance") * (1 + a.QualityBonus(gem.Quality, "active_skill_knockback_distance_+%_final")/100)
	case shockChain:
		r.Modifiers.Add("Damage.lightning", modifier.More, a.QualityBonus(gem.Quality, "active_skill_lightning_damage_+%_final"), source)
	case rockBlast:
		r.Modifiers.Add("IgniteChance", modifier.More, val("active_skill_ignite_chance_+%_final"), source)
		r.Modifiers.Add("IgniteDuration", modifier.More, val("active_skill_ignite_duration_+%_final"), source)
		r.Stats["BreakFromIgnitePct"] = val("armour_break_for_%_of_ignite_damage_over_ignite_duration")
	}
}

func (a *attackSeries) setupTerrain(m build.Model, g *damageGroup, r *calculation.Result, parts []clientmeta.Part) bool {
	if !seriesTerrain(a.id) {
		return false
	}
	q := &terrainAttack{seconds: sequenceDuration(g, a.part, a.level)}
	a.terrain = q
	if a.other.Damage[a.level] > 0 {
		a.follow = &followup{normal: g.areaFollowup(a.other)}
	}
	switch a.id {
	case stormLance:
		q.limit = max(1, int(g.damage.Stats["StormLanceLimit"]))
		q.hits = int(configured(m, "stormLanceHits", 1))
		a.follow.charged = g.areaFollowup(parts[2])
		a.follow.burst = g.areaFollowup(parts[3])
		assumption(r, "attack.lance", "За одно применение учитывается одно копьё в пределах досягаемости. Первый разряд происходит через полный интервал. При детонации цель пересекает один луч, если не задано иное.")
	case glacialLance:
		q.glacial(m, g, a)
		assumption(r, "attack.glacial", "Осколки первого копья взрываются только после расхода заряда. Число попаданий по цели зависит от траектории.")
	case windSerpent:
		q.chargeNeed = int(a.part.Value(a.level, "active_skill_requires_X_frenzy_charges"))
		q.extra = g.damage.Stats["WindKnockback"]
		if a.unique {
			q.extra *= 1 + a.part.Value(a.level, "knockback_distance_+%_final_vs_unique_enemies")/100
		}
		assumption(r, "attack.serpent", "Укол и каждый змей задевают цель один раз. Перемещение противника после отбрасывания не моделируется.")
	case shockChain:
		q.arrow(m, a, r)
	case volcanicFissure:
		q.molten(m, a, r)
	case forgeFall:
		q.anvilSetup(m, g, a, r)
	case rockBlast:
		q.hits = int(min(a.other.Value(a.level, "base_number_of_projectiles"), configured(m, "moltenShrapnelHits", 0)))
		assumption(r, "attack.molten", "Основная цель получает взрыв. Осколки летят за цель, дополнительные попадания учитываются по заданному числу пересечений.")
	}
	return true
}
func (q *terrainAttack) glacial(m build.Model, g *damageGroup, a *attackSeries) {
	q.delay = g.damage.Mods.Resolve("SkillDuration", nil).Apply(a.part.Value(a.level, "base_secondary_skill_effect_duration")/1000, modifier.Exact)
	q.hits = int(configured(m, "lanceShrapnelHits", 1))
	g.damage.Stats["FreezeMultiplier"] = 1 + g.damage.Stats["ColdHitFreezePct"]/100
	shot := &a.follow.normal.damage
	shot.Stats["FreezeMultiplier"] = 1 + a.other.Value(a.level, "active_skill_hit_damage_freeze_multiplier_+%_final")/100
	shot.Mods = slices.DeleteFunc(slices.Clone(shot.Mods), func(v modifier.Modifier) bool {
		return v.Stat == "ChillMagnitude" && v.Source == gemSource(g.index, 1, build.Gem{ID: g.id})
	})
	shot.Mods.Add("ChillMagnitude", modifier.More, a.other.Value(a.level, "active_skill_chill_effect_+%_final"), a.id)
}

func (f *fight) frenzyReady(g *damageGroup) bool {
	if g.series == nil || g.series.terrain == nil || g.series.terrain.chargeNeed == 0 {
		return true
	}
	if f.charges.pools[frenzy].current >= float64(g.series.terrain.chargeNeed) && g.bonus("NoChargeSpend") == 0 {
		return true
	}
	f.charges.pools[frenzy].missed++
	f.record(g, "skip", 0, 0)
	return false
}
func (f *fight) terrainCharges(g *damageGroup) {
	a := g.series
	if a == nil || a.terrain == nil {
		return
	}
	q := a.terrain
	q.spent = 0
	if f.charges.pools[frenzy].current < 1 {
		return
	}
	switch a.id {
	case windSerpent:
		q.spent = int(f.charges.consume(g, frenzy, math.Inf(1)))
	case glacialLance, stormLance:
		q.spent = int(f.charges.consume(g, frenzy, 1))
	}
}

func (f *fight) terrainStrike(g *damageGroup, a *attackSeries, factor float64) {
	q := a.terrain
	switch a.id {
	case forgeFall:
		f.queueAttack(scheduledAttack{at: f.now + q.delay, hit: g, anvil: true, factor: factor})
		return
	case shockChain:
		f.arrowChain(g, a, factor)
		return
	}
	f.strikeOnce(g, factor)
	switch a.id {
	case windSerpent:
		f.gems.add("WindSerpents", float64(q.spent))
		f.gems.stats["WindKnockbackDistance"] = q.extra
		for range q.spent {
			f.followupHit(g, a.follow.normal, factor)
		}
	case glacialLance:
		f.gains.chilled.start(f.now, f.seconds, q.seconds*1000, 1)
		if q.spent > 0 {
			f.queueShrapnel(g, a, factor)
		}
	case stormLance:
		f.lodgeLance(g, a, factor)
	case volcanicFissure:
		f.createFissure(g, a, factor)
	case rockBlast:
		for range q.hits {
			f.followupHit(g, a.follow.normal, factor)
		}
	}
}
func (f *fight) queueShrapnel(g *damageGroup, a *attackSeries, factor float64) {
	for range a.terrain.hits {
		a.follow.pending++
		f.queueAttack(scheduledAttack{at: f.now + a.terrain.delay, owner: g, hit: a.follow.normal, factor: factor})
	}
}
