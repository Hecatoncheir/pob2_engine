package engine

import (
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func weaponAction(m build.Model, r *calculation.Result, g build.Gem, source, id string) {
	if clientmeta.SunderingExplosion(id) {
		sunderingStats(r, g, source, id)
		return
	}
	if seriesTerrain(id) {
		terrainStats(r, g, source, id)
		return
	}
	if id == rainSteelAction || distantAttack(id) {
		distantStats(m, r, g, source)
		return
	}
	if hasWeaponSequence(id) {
		sequenceStats(r, g, source, id)
		return
	}
	switch id {
	case bearRampageAction:
		bearRampageStats(m, r, g, source)
		return
	case flameBreathAction:
		flameBreathStats(m, r, g, source)
		return
	case bearFuryAction:
		bearFuryStats(m, r, g, source)
		return
	case worldcutterAction:
		worldcutterStats(m, r, g, source)
		return
	}
	if clientmeta.FormAttack(id) {
		formStats(m, r, g, source)
		return
	}
	switch id {
	case agnarImpact:
		fangsOfAgnarStats(r, g, source)
		return
	case cracklingPalmBolt, gelidPalmBolt:
		palmBoltStats(r, g, source)
		return
	case oilBarrageAction, oilBarrageEmpowered:
		oilBarrageStats(r, g, source, id)
		return
	case hollowFocusWave:
		hollowFocusStats(r, g, source)
		return
	case elementalSiphonAction:
		elementalSiphonStats(r, g, source)
		return
	case crushingFearAction:
		crushingFearStats(m, r, g, source)
		return
	case superchargedSlamAction:
		superchargedSlamStats(m, r, g, source)
		return
	case "EvisceratePlayer":
		eviscerateStats(r, g, source)
		return
	case "DetonatingArrowPlayer":
		detonatingArrowStats(m, r, g, source)
		return
	case "PoisonBurstArrowPlayer", "GasArrowPlayer":
		poisonArrowStats(r, g, source)
		return
	case "EngagePlayer", "DisengagePlayer", "FangsOfFrostPlayer", "EscapeShotPlayer", "StormcallerArrowPlayer", "LightningSpearPlayer":
	case "FlickerStrikePlayer", "SpiralVolleyPlayer", "KillingPalmPlayer", "CullTheWeakPlayer":
		chargeStrike(m, r, g, source, id)
		return
	case "StormWavePlayer", "WhirlingAssaultPlayer", "RakePlayer", "TempestFlurryPlayer", "GaleStrikePlayer":
	default:
		return
	}
	a := clientmeta.Actions(g.ID)[0].Root
	p := a.Parts[0]
	value := func(k string) float64 { return p.Value(g.Level, k) + a.QualityBonus(g.Quality, k) }
	s := r.Stats
	s["ActionRadiusMetres"] = value("active_skill_base_area_of_effect_radius") / 10
	s["ActionWidthMetres"] = value("active_skill_base_secondary_area_of_effect_radius") / 10
	s["ActionMeleeRangeBonus"] = value("melee_range_+") / 10
	if v := value("active_skill_hit_damage_stun_multiplier_+%_final"); v != 0 {
		r.Modifiers.Add("StunBuildup", modifier.More, v, source)
	}
	switch id {
	case "EscapeShotPlayer", "FangsOfFrostPlayer":
		s["ColdHitFreezePct"] = value("active_skill_hit_damage_freeze_multiplier_+%_final")
		r.Modifiers.Add("ChillMagnitude", modifier.More, value("active_skill_chill_effect_+%_final"), source)
	case "StormcallerArrowPlayer":
		r.Modifiers.Add("ShockDuration", modifier.Increase, value("shock_duration_+%"), source)
	case "LightningSpearPlayer":
		s["SpearShards"] = a.Parts[1].Value(g.Level, "base_number_of_projectiles") + math.Floor(value("base_number_of_projectiles"))
		r.Modifiers.Add("ShockChance", modifier.More, value("active_skill_shock_chance_+%_final"), source)
		assumption(r, source, "Копья и осколки поражают разные соседние цели с той же защитой, по одному попаданию на противника. Их урон показан отдельно.")
	case "StormWavePlayer":
		r.Modifiers.Add("ShockChance", modifier.More, value("active_skill_shock_chance_+%_final"), source)
	case "RakePlayer":
		r.Modifiers.Add("BleedChance", modifier.Base, value("base_chance_to_inflict_bleeding_%"), source)
		r.Modifiers.Add("Damage", modifier.More, dashDamage(m, r, a, p, g, source), source)
	case "GaleStrikePlayer":
		s["DazeChance"] = value("base_chance_to_daze_%")
		distance := min(1, configured(m, "enemyDistance", 0)*10/max(1, value("generic_knockback_distance_limit")))
		s["KnockbackDistanceMultiplier"] = 1 + ((1-distance)*value("generic_knockback_+%_final_at_min_distance")+distance*value("generic_knockback_+%_final_at_max_distance"))/100
		r.Modifiers.Add("Damage", modifier.More, distance*value("wind_blast_damage_+%_final_from_distance"), source)
		assumption(r, source, "Изменение отбрасывания и бонуса качества по расстоянию оценено линейно между границами из клиента.")
	case "WhirlingAssaultPlayer":
		assumption(r, source, "Число контактов при движении задаётся в условиях попаданий за применение. По умолчанию цель пересекает один взмах.")
	}
}

func dashDamage(m build.Model, r *calculation.Result, a clientmeta.Action, p clientmeta.Part, g build.Gem, source string) float64 {
	const key = "base_additional_damage_from_distance_+%_final"
	distance := max(.1, p.Stats["base_melee_dash_range"]/10)
	pct := p.Stats[key] + a.QualityBonus(g.Quality, key)
	r.Stats["DashDistanceMetres"] = min(distance, configured(m, "actionTravel", 0))
	assumption(r, source, "Прибавка за рывок оценена пропорционально пройденному пути до максимальной дальности рывка из клиента.")
	return pct * r.Stats["DashDistanceMetres"] / distance
}

func (a *attackSeries) tempestTime(uses int) float64 {
	switch uses % 4 {
	case 2:
		return 1 + a.other.Stats["supplementary_stat_container_attack_speed_+%_final"]/100
	case 3:
		return 1 + a.final.Stats["supplementary_stat_container_attack_speed_+%_final"]/100
	}
	return 1
}

func (f *fight) tempestStrike(g *damageGroup, factor float64) {
	a := g.series
	switch int(g.uses) % 4 {
	case 3:
		for range 3 {
			f.strikeOnce(g, a.ratio*factor)
		}
		a.secondaryHits += 2
	case 0:
		before := g.damage
		g.damage.Mods = slices.Clone(before.Mods)
		g.damage.Mods.Add("ShockChance", modifier.More, a.final.Stats["active_skill_shock_chance_+%_final"], "attack.final")
		g.damage.Mods.Add("ShockMagnitude", modifier.Increase, a.final.Stats["shock_effect_+%"], "attack.final")
		ratio := a.final.Damage[a.level] / a.part.Damage[a.level]
		f.finalStrike(g, ratio*factor)
		a.finalHits++
		g.damage = before
	default:
		f.strikeOnce(g, factor)
	}
}

// Обычные и завершающие удары независимо поддерживают шок. Для
// среднего бонуса учитываем сильнейший из действующих эффектов.
func (a *attackSeries) tempestShock(d native.SkillDamage, rate, strikes float64) float64 {
	if strikes <= 0 || a.finalHits == 0 {
		return 0
	}
	ordinary := d.Calculate(rate*(strikes-a.finalHits)/strikes, nil).Shock
	final := d.Scaled(a.final.Damage[a.level] / a.part.Damage[a.level])
	final.Mods = slices.Clone(final.Mods)
	final.Mods.Add("ShockChance", modifier.More, a.final.Stats["active_skill_shock_chance_+%_final"], "attack.final")
	final.Mods.Add("ShockMagnitude", modifier.Increase, a.final.Stats["shock_effect_+%"], "attack.final")
	extra := final.Calculate(rate*a.finalHits/strikes, nil).Shock
	limit := final.Mods.Resolve("ShockMagnitude", nil).Apply(clientmeta.Ailments().ShockPct, modifier.Exact)
	return max(ordinary, extra+ordinary*(1-min(1, extra/math.Max(.01, limit))))
}

// Повторы и расход зарядов проводит общая очередь. Снаряды кругового
// залпа не умножают урон одиночной цели на число направлений.
func chargeStrike(m build.Model, r *calculation.Result, g build.Gem, source, id string) {
	a := clientmeta.Actions(g.ID)[0].Root
	p := a.Parts[0]
	quality := func(key string) float64 { return a.QualityBonus(g.Quality, key) }
	switch id {
	case "EngagePlayer", "DisengagePlayer", "FangsOfFrostPlayer", "EscapeShotPlayer", "StormcallerArrowPlayer", "LightningSpearPlayer":
	case "FlickerStrikePlayer":
		r.Modifiers.Add("CritChance", modifier.More, quality("active_skill_critical_strike_chance_+%_final"), source)
		r.Stats["RepeatsPerPowerCharge"] = p.Stats["flicker_strike_additional_flickers_from_power_charges"]
		r.Stats["RepeatAttackSpeedMorePct"] = p.Stats["flicker_strike_repeat_attack_speed_+%_final"]
	case "SpiralVolleyPlayer":
		r.Modifiers.Add("VolleyChains", modifier.Base, p.Stats["spiral_volley_X_chains_per_frenzy_charge_consumed"], source)
		r.Stats["VolleyProjectiles"] = p.Stats["base_number_of_projectiles"] + quality("base_number_of_projectiles") + r.Modifiers.Resolve("AdditionalProjectiles", nil).Base
		assumption(r, source, "Рассчитано одно попадание залпа по цели. Число переходов между другими врагами показано отдельно.")
	default:
		addCullStrike(m, r, a, g, source)
	}
}

func addCullStrike(m build.Model, r *calculation.Result, a clientmeta.Action, g build.Gem, source string) {
	p := a.Parts[0]
	chargeType := power
	kind := "power"
	if a.ID == "CullTheWeakPlayer" {
		chargeType = frenzy
		kind = "frenzy"
	}
	rank := "normal_and_magic_monsters"
	if m.Config["enemyUnique"].Value == "true" {
		rank = "unique_monsters"
	} else if m.Config["enemyRare"].Value == "true" {
		rank = "rare_monsters"
	}
	add := func(key string, v float64) { r.Modifiers.Add(key, modifier.Base, v, source) }
	add("Cull", 1)
	add("AlwaysHit", 1)
	add("CullStrike"+chargeNames[chargeType], p.Stats["skill_grant_X_"+kind+"_charges_against_"+rank])
	add("CullExtraTargets", min(max(0, configured(m, "cullableNearby", 0)), max(0, p.Value(g.Level, "skill_maximum_culling_dashes")-1)))
	add("RecoverManaCull", a.QualityBonus(g.Quality, "recover_%_maximum_mana_on_cull"))
	add("ExtraFrenzyCharge", a.QualityBonus(g.Quality, "chance_to_gain_1_more_charge_%"))
	r.Stats["DashRangeMetres"] = p.Stats["base_melee_dash_range"] / 10
	prepareCull(m, r)
	assumption(r, source, "Для дополнительных рывков заданы обычные цели в пределах досягаемости. Каждая даёт один заряд. Их урон не прибавляется к DPS по основной цели.")
}
func (f *fight) cullDashes(g *damageGroup) {
	kind, n := power, g.bonus("CullStrikePower")
	if n == 0 {
		kind, n = frenzy, g.bonus("CullStrikeFrenzy")
	}
	if n <= 0 {
		return
	}
	f.charges.grant(f.now, g, kind, n)
	g.support.cullDashes = 1
	for range int(g.bonus("CullExtraTargets")) {
		f.charges.grant(f.now, g, kind, 1)
		g.support.cullDashes++
	}
}
