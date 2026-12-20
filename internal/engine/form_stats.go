package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Все величины берём из текущей части и её шкалы качества.
// Вторая часть может быть другим ударом или заменой первой.
func formStats(m build.Model, r *calculation.Result, g build.Gem, source string) {
	a := clientmeta.Actions(g.ID)[0].Root
	value := func(k string) float64 { return a.Parts[0].Value(g.Level, k) + a.QualityBonus(g.Quality, k) }
	s := r.Stats
	s["ActionRadiusMetres"] = value("active_skill_base_area_of_effect_radius") / 10
	switch a.ID {
	case moltenCrashAction:
		r.Modifiers.Add("UsesRage", modifier.Base, 1, source)
		distance := configured(m, "moltenCrashDistance", 0)
		if distance*10 >= value("leap_slam_animation_distance_threshold") {
			s["MoltenCrashTravelSeconds"] = value("skill_added_attack_time_by_distance_ms") / 1000
			r.Modifiers.Add("Seconds", modifier.Base, s["MoltenCrashTravelSeconds"], source+".travel")
		}
	case "BearMaulPlayer":
		r.Modifiers.Add("UsesRage", modifier.Base, 1, source)
		r.Modifiers.Add("RageOnMeleeHit", modifier.Base, math.Floor(value("gain_x_rage_on_attack_hit")), source)
	case "FuriousSlamPlayer":
		r.Modifiers.Add("UsesRage", modifier.Base, 1, source)
		r.Modifiers.Add("CreatesJagged", modifier.Base, 1, source)
		r.Modifiers.Add("StunBuildup", modifier.More, value("active_skill_hit_damage_stun_multiplier_+%_final"), source)
		r.Modifiers.Add("GainPhysical", modifier.Base, value("non_skill_base_all_damage_%_to_gain_as_physical"), source)
		s["EnragedRadiusMetres"] = a.Parts[1].Value(g.Level, "active_skill_base_area_of_effect_radius") / 10
	case "LunarAssaultPlayer":
		s["ColdHitFreezePct"] = value("active_skill_hit_damage_freeze_multiplier_+%_final")
		s["LunarColdPct"] = value("active_skill_base_physical_damage_%_to_gain_as_cold")
		r.Modifiers.Add("ChillMagnitude", modifier.More, value("active_skill_chill_effect_+%_final"), source)
	case "WolfCrossSlashPlayer":
		s["ActionWidthMetres"] = value("active_skill_base_secondary_area_of_effect_radius") / 10
	case "RollingMagmaPlayer":
		s["MagmaChains"] = value("number_of_chains")
		s["MagmaMorePerChain"] = value("skill_damage_+%_final_per_chain_from_skill_specific_stat")
		r.Modifiers.Add("IgniteChance", modifier.More, value("active_skill_ignite_chance_+%_final"), source)
		r.Modifiers.Add("IgniteMagnitude", modifier.More, value("active_skill_ignite_effect_+%_final"), source)
	case "WingBlastPlayer":
		s["WingChargeChance"] = value("wing_blast_chance_to_gain_power_charge_on_stun_%")
		limit := max(1, value("generic_knockback_distance_limit"))
		dist := min(1, configured(m, "enemyDistance", 0)*10/limit)
		s["KnockbackDistanceMultiplier"] = 1 + ((1-dist)*value("generic_knockback_+%_final_at_min_distance")+dist*value("generic_knockback_+%_final_at_max_distance"))/100
	case "WyvernRendPlayer":
		s["RendLightningPct"] = value("wyvern_devour_base_all_damage_%_to_gain_as_lightning")
		s["RendDurationMS"] = value("base_skill_effect_duration")
	}
}

// Прибавка качества считается от физического урона до превращения в холод.
// Сама прибавка не увеличивает базу для остальных источников урона.
func lunarGain(r *calculation.Result) {
	if pct := r.Stats["LunarColdPct"]; pct > 0 {
		lo, hi := addedRange(r.Modifiers, "physical")
		base := weaponStats{Min: r.Stats["WeaponPhysicalMin"] + lo, Max: r.Stats["WeaponPhysicalMax"] + hi}
		addRange(r, "cold", base, pct/100, "skill.lunar")
	}
}
