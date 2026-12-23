package engine

import (
	"maps"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

var linkedStats = map[string][2]string{
	"non_skill_base_all_damage_%_to_gain_as_fire": {"GainFire", modifier.Base},
	"support_cold_and_lightning_damage_+%_final":  {"Damage.coldOrLightning", modifier.More},
	"inflict_exposure_for_x_ms_on_ignite":         {"ExposureOnIgniteMS", modifier.Base},

	"support_concentrated_effect_skill_area_of_effect_+%_final": {"TrapArea", modifier.More},
	"support_area_concentrate_area_damage_+%_final":             {"Damage.attackArea", modifier.More},
	"support_attack_skills_elemental_damage_+%_final":           {"Damage.elementalAttack", modifier.More},
	"support_gem_elemental_damage_+%_final":                     {"Damage.elemental", modifier.More},
	"non_skill_base_all_damage_%_to_gain_as_cold":               {"GainCold", modifier.Base},
	"support_fire_and_lightning_damage_+%_final":                {"Damage.fireOrLightning", modifier.More},
	"attack_speed_+%": {"Speed.attack", modifier.Increase},
	"support_hypothermia_hit_damage_freeze_multiplier_+%_final": {"FreezeBuildup", modifier.More},
	"freeze_duration_+%":                                     {"FreezeDuration", modifier.Increase},
	"base_skill_area_of_effect_+%":                           {"TrapArea", modifier.Increase},
	"hazard_rearm_surpassing_%_chance":                       {"Rearm", modifier.Base},
	"support_multithrow_damage_+%_final":                     {"Damage.trap", modifier.More},
	"base_added_cooldown_count":                              {"TrapUses", modifier.Base},
	"base_number_of_additional_traps_to_attempt_to_throw":    {"ExtraTraps", modifier.Base},
	"support_clustertrap_damage_+%_final":                    {"Damage.trap", modifier.More},
	"support_ice_bite_buff_grant_%_added_cold_attack_damage": {"BiteCold", modifier.Base},
	"support_ice_bite_base_buff_duration":                    {"BiteMS", modifier.Base},
	"support_ice_bite_vs_unique_buff_duration_+%_final":      {"BiteUnique", modifier.More},
}

func linkedSupport(r *calculation.Result, g build.Gem, source string) bool {
	chains := clientmeta.Actions(g.ID)
	if len(chains) != 1 || len(chains[0].Root.Parts) != 1 {
		return false
	}
	p := chains[0].Root.Parts[0]
	if p.Stats["supported_fire_skill_gem_level_+"] > 0 && r.Stats["LinkedFireBonus"] > 0 {
		return true
	}
	if r.Stats["HazardTrigger"] > 0 && (p.ID == "SupportChainPlayerTwo" || p.ID == "SupportForkPlayer") {
		assumption(r, source, g.Name+" меняет последующие попадания по другим целям. В расчёте один первичный снаряд.")
		return true
	}
	if p.Has("culling_strike_vs_rare_or_unique_enemy") && r.Stats["HazardTrigger"] > 0 {
		r.Stats["CullRareUnique"] = 1
		r.Stats["CullBonusPct"] = p.Stats["support_culling_strike_threshold_+%_on_cull_for_seconds_from_code"]
		return true
	}
	if len(p.Stats) == 0 {
		return false
	}
	for key := range p.Stats {
		if _, ok := linkedStats[key]; !ok {
			return false
		}
	}
	for _, flag := range p.Flags {
		if flag != "cannot_inflict_elemental_ailments" {
			return false
		}
	}
	if p.Has("cannot_inflict_elemental_ailments") {
		r.Stats["ElementalFocus"] = 1
	}
	for _, key := range slices.Sorted(maps.Keys(p.Stats)) {
		value := p.Stats[key]
		rule := linkedStats[key]
		r.Modifiers.Add(rule[0], rule[1], value, source)
	}
	return true
}
