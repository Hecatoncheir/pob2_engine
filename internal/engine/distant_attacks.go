package engine

import (
	"math"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func distantAttack(id string) bool {
	switch id {
	case "HammerOfTheGodsPlayer", "GuillotineDropPlayer", "PhantasmalArrowPlayer", "ElectrocutingArrowPlayer", "RighteousDescentPlayer", "SpearOfSolarisImpactPlayer", "SandblastPlayer":
		return true
	case starbornOnslaught:
		return true
	}
	return false
}

func pairedHammer(skill string) bool {
	for _, key := range []string{"PerfectStrike", "LeapSlam", "HammerOfTheGods", "GuillotineDrop"} {
		if strings.HasSuffix(skill, "/SkillGem"+key) {
			return true
		}
	}
	return false
}

func distantStats(m build.Model, r *calculation.Result, gem build.Gem, source string) {
	a := clientmeta.Actions(gem.ID)[0].Root
	p, s := a.Parts[0], r.Stats
	val := func(k string) float64 { return p.Value(gem.Level, k) }
	if p.Has("global_always_hit") {
		r.Modifiers.Add("AlwaysHit", modifier.Base, 1, source)
	}
	if p.Has("global_bleed_on_hit") {
		r.Modifiers.Add("BleedChance", modifier.Base, 100, source)
	}
	if p.Has("kill_enemy_on_hit_if_under_10%_life") {
		s["ExecutionThresholdPct"] = 10
		s["ExecutionEnemyLifePct"] = configured(m, "enemyLifePct", 100)
	}
	s["ImpactDelaySeconds"] = val("skill_unscalable_fall_time_ms") / 1000
	if a.ID == "RighteousDescentPlayer" {
		s["NearbyDivineFragments"] = configured(m, "divineFragments", 0)
	}
	if a.ID == "ElectrocutingArrowPlayer" {
		s["ElectrocutingRodMS"] = val("base_skill_effect_duration")
		s["RodExtraLightningPct"] = val("electrocuting_arrow_%_damage_gained_as_extra_lightning_on_debuffed_target") + a.QualityBonus(gem.Quality, "electrocuting_arrow_%_damage_gained_as_extra_lightning_on_debuffed_target")
	}
	if need := val("active_skill_requires_X_glory"); need > 0 {
		r.Modifiers.Add("SupportGlory", modifier.Base, need, source)
		gloryAttackStats(m, r, a, gem, source)
	}
	if a.ID == starbornOnslaught {
		starbornStats(r, gem, a, source)
	}
}

func gloryAttackStats(m build.Model, r *calculation.Result, a clientmeta.Action, gem build.Gem, source string) {
	val := func(k string) float64 { return a.Parts[0].Value(gem.Level, "active_skill_"+k) }
	gain := r.Modifiers.Resolve("GloryGeneration", nil).Apply(.01, modifier.Exact)
	s := r.Stats
	s["GloryFromStun"] = val("generates_mp_%_glory_per_heavy_stun") * gain
	s["GloryFromFreeze"] = val("generates_mp_%_glory_per_freeze") * gain
	s["GloryFromShock"] = val("hundred_times_generates_glory_per_shock") * gain
	s["GloryFromIgnite"] = val("hundred_times_generates_glory_per_ignite") * gain
	if v := val("generates_mp_%_glory_per_attack_hit"); v > 0 {
		if freezeRank(m) == 3 {
			v *= 1 + a.Parts[0].Value(gem.Level, "glory_generated_from_unique_monsters_+%_final")/100
		}
		r.Modifiers.Add("GloryPerAttack", modifier.Base, v, source)
	}
}

func (f *fight) actionGlory(owner *damageGroup, event string) {
	f.gainFury(owner, event)
	for _, g := range f.conditional {
		if owner == g {
			continue
		}
		v := &g.support.combat
		if f.now+timeEpsilon < v.attackReady {
			continue
		}
		n := g.damage.Stats["GloryFrom"+event]
		if n <= 0 {
			continue
		}
		if event == "Stun" || event == "Freeze" {
			n *= f.charges.enemyPower
		}
		v.earn(f.now, n)
		v.attackReady = f.now + .5
	}
}

func (f *fight) distantStrike(g *damageGroup, a *attackSeries, factor float64) {
	switch a.id {
	case "HammerOfTheGodsPlayer", "GuillotineDropPlayer":
		when := f.now + g.damage.Stats["ImpactDelaySeconds"]
		g.support.combat.attackReady = max(when, g.support.combat.attackReady)
		if when <= f.seconds+timeEpsilon {
			f.queueAttack(scheduledAttack{hit: g, at: when, factor: factor, falling: true})
		}
	case "PhantasmalArrowPlayer":
		f.strikeOnce(g, factor)
		if a.follow != nil {
			f.scheduleAttack(g, factor)
		}
	case "ElectrocutingArrowPlayer":
		f.conductorArrow(g, a, factor)
	case "RighteousDescentPlayer":
		f.divineLeap(g, a, factor)
	case "SpearOfSolarisImpactPlayer":
		f.solaris(g, a, factor)
	case "SandblastPlayer":
		f.sandVortex(g, a, factor)
	case starbornOnslaught:
		f.starbornStrike(g, a, factor)
	}
}

func (f *fight) fallingHit(g *damageGroup, factor float64) {
	f.extraStrike(g, factor)
	f.gems.add("FallingImpacts", 1)
	s := g.damage.Stats
	if s["ExecutionEnemyLifePct"] < s["ExecutionThresholdPct"] {
		f.gems.add("GuillotineCulls", 1)
	}
}

func (f *fight) conductorArrow(g *damageGroup, a *attackSeries, factor float64) {
	f.strikeOnce(g, factor)
	if a.sequence.landed.take(g.damage.ExpectedHits()) < 1 {
		return
	}
	s := g.damage.Stats
	ms := g.damage.Mods.Resolve("SkillDuration", nil).Apply(s["ElectrocutingRodMS"], modifier.Exact)
	f.gains.rod.start(f.now, f.seconds, ms, s["RodExtraLightningPct"])
	f.gems.add("RodsAttached", 1)
}

func (f *fight) removeRod() {
	w := &f.gains.rod
	if w.end <= f.now {
		return
	}
	w.uptime -= w.end - f.now
	w.end = f.now
	f.gems.add("RodsConsumed", 1)
}

func (f *fight) divineLeap(g *damageGroup, a *attackSeries, factor float64) {
	s := g.damage.Stats
	if a.sequence.hits >= int(s["NearbyDivineFragments"]) {
		f.strikeOnce(g, factor)
		return
	}
	a.sequence.hits++
	g.ready = f.now
	f.gems.add("DivineFragmentsConsumed", 1)
	v := &f.gems.divine
	v.end = f.now + 2
	v.life = f.gems.stats["Life"] * a.other.Value(a.level, "recover_%_of_life_over_2_seconds_when_consuming_a_divine_fragment") / 200
	v.mana = f.gems.stats["Mana"] * a.other.Value(a.level, "recover_%_of_mana_over_2_seconds_when_consuming_a_divine_fragment") / 200
	f.strikeOnce(g, factor*a.ratio)
}

type divineRecovery struct{ life, mana, end float64 }

func (t *gemTimeline) divineTick(f *fight, from, to float64) {
	v := t.divine
	span := min(v.end, to) - from
	if span <= 0 {
		return
	}
	life, mana := f.life.current, f.mana.current
	f.life.restore(span * v.life)
	f.mana.restore(span * v.mana)
	t.add("DivineLifeRecovered", f.life.current-life)
	t.add("DivineManaRecovered", f.mana.current-mana)
}

func (f *fight) solaris(g *damageGroup, a *attackSeries, factor float64) {
	f.strikeOnce(g, factor)
	if a.follow == nil || a.follow.charged == nil {
		return
	}
	delay := a.other.Value(a.level, "solaris_spear_pulse_delay_ms") / 1000
	count := int(a.other.Value(a.level, "solaris_spear_number_of_pulses"))
	duration := float64(count) * delay
	f.emitPulses(g, a.follow.normal, factor, delay, count)
	ground := a.follow.charged.damage
	active := max(0, min(duration, f.seconds-f.now))
	if !ground.Mods.Resolve("CannotIgnite", nil).Known {
		g.oilDamage += active * ground.GroundIgniteDPS(ground.Stats["FireAverage"]*factor)
	}
	f.gems.add("SolarisGroundSeconds", active)
}

func (f *fight) sandVortex(g *damageGroup, a *attackSeries, factor float64) {
	if a.follow == nil {
		return
	}
	interval := a.other.Value(a.level, "sand_disk_hit_frequency_ms") / 1000
	length := sequenceDuration(g, a.other, a.level)
	if interval <= 0 {
		return
	}
	pct := a.other.Value(a.level, "sand_vortex_duration_+%_final_per_newly_created_disk_radius") * float64(a.sequence.hits)
	length *= 1 + min(pct, a.other.Value(a.level, "sand_vortex_maximum_duration_+%_final_per_newly_created_disk_radius"))/100
	f.emitPulses(g, a.follow.normal, factor, interval, int(math.Floor(length/interval+timeEpsilon)))
	g.support.combat.attackReady = f.now + length
}

func (f *fight) emitPulses(g, hit *damageGroup, factor, interval float64, count int) {
	g.support.combat.attackReady = f.now + interval*float64(count)
	for i := 1; i <= count; i++ {
		when := f.now + interval*float64(i)
		if when > f.seconds+timeEpsilon {
			return
		}
		g.series.follow.pending++
		f.queueAttack(scheduledAttack{hit: hit, owner: g, at: when, factor: factor})
	}
}

func (f *fight) conductiveTarget() bool {
	return f.now < f.hazards.voltaic.end || f.now < f.gains.rod.end
}

func (a *attackSeries) setupDistant(m build.Model, g *damageGroup, r *calculation.Result, parts []clientmeta.Part) {
	switch a.id {
	case starbornOnslaught:
		a.sequence.hits = int(min(configured(m, "starbornExplosionHits", 0), g.damage.Stats["StarbornExplosionLimit"]))
		a.follow = &followup{normal: g.areaFollowup(a.other)}
	case "PhantasmalArrowPlayer":
		hit := g.areaFollowup(a.other)
		hit.damage.Mods.Add("IgniteChance", modifier.More, a.other.Value(a.level, "active_skill_ignite_chance_+%_final"), a.id)
		a.follow = &followup{normal: hit, delay: sequenceDuration(g, a.part, a.level)}
		assumption(r, g.id, "Цель остаётся у стрелы до взрыва. Поджог соседних врагов не добавляется к урону основной цели.")
	case "SpearOfSolarisImpactPlayer":
		if len(parts) < 3 {
			warn(r, g.id, "Для луча Солярис не найдено действие области огня.")
			return
		}
		a.follow = &followup{normal: g.areaFollowup(a.other), charged: g.areaFollowup(parts[2])}
		assumption(r, g.id, "Цель остаётся в луче на время импульсов. Поджог земли оценён на тот же период по огненной части завершающего действия.")
	case "SandblastPlayer":
		a.sequence.hits = int(configured(m, "sandVortexDisks", 0))
		a.follow = &followup{normal: g.areaFollowup(a.other)}
		assumption(r, g.id, "Один диск на цели. Дополнительные диски удлиняют вихрь до предела, число задаётся в условиях.")
	case "GuillotineDropPlayer":
		assumption(r, g.id, "Добивание проверяется по заданной доле жизни до попадания. Урон от самого добивания в DPS не прибавляется.")
	}
}
