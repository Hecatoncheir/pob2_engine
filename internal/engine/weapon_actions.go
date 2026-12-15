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
	switch id {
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
		f.strikeOnce(g, ratio*factor)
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
