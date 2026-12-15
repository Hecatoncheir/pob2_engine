package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Условия описывают один снимок боя. Расход и накопление за время
// ротации обрабатываются отдельно для каждой группы.
func perCounter(key string, op supportOp) supportOp {
	return func(a supportAction, v float64) { op(a, v*math.Max(0, a.input(key))) }
}

func lifeComparison(a supportAction, v float64) {
	player := configured(a.m, "playerLifePct", 100)
	target := configured(a.m, "enemyLifePct", 100)
	if target > player && v > 0 || target < player && v < 0 {
		more("Damage.melee")(a, v)
	}
}

func longshot(a supportAction, v float64) {
	// Границы дистанции те же, что у пути дальнего боя на дереве.
	ratio := min(1, max(0, (a.input("enemyDistance")-3.5)/3.5))
	more("Damage.attack")(a, v*ratio)
	a.r.Stats["LongshotMorePct"] = v * ratio
}

func countEffects(r *calculation.Result, m build.Model) {
	impactConditions(m, r)
	supportControl(m, r)
	if len(r.Modifiers) == 0 {
		return
	}
	s := r.Stats
	mods := &r.Modifiers
	base := func(k string) float64 { return mods.Resolve(k, nil).Base }
	for _, pair := range [][2]string{{"FlukeDamage", "Damage"}, {"FlukeArea", "SkillArea"}, {"FlukeSpeed", "ProjectileSpeed"}} {
		name, stat := pair[0], pair[1]
		if pct := base(name); pct != 0 {
			mods.Add(stat, modifier.More, pct, "support.fluke")
		}
	}
	timedBonuses(r, m)
	if cap := base("PoisonHitCap"); cap > 0 {
		v := min(cap, base("PoisonHitPerStack")*configured(m, "targetPoisonStacks", 0))
		mods.Add("Damage.hit", modifier.More, v, "support.targetPoison")
		s["PoisonHitMorePct"] = v
	}
	if limit := base("ComboLimit"); limit > 0 {
		stacks := min(limit, math.Floor(configured(m, "baseCombo", 0)))
		s["SupportComboStacks"] = stacks
		s["ComboNextDamagePct"] = stacks * base("ComboDamage")
		mods.Add("SkillArea", modifier.Increase, stacks*base("ComboArea"), "support.combo")
	}
	if d := base("MomentumDistance"); d > 0 {
		achieved := math.Floor(configured(m, "actionTravel", 0) * 10 / d)
		s["MomentumThresholdMetres"] = d / 10
		if achieved > 0 {
			mods.Add("Damage", modifier.More, base("MomentumDamage"), "support.momentum")
		}
	}
	if penalty := base("ActionPenalty"); penalty != 0 {
		chains := clientmeta.Actions(primaryGem(m).ID)
		if len(chains) > 0 && len(chains[0].Root.Parts) > 0 {
			reduction := chains[0].Root.Parts[0].Value(primaryGem(m).Level, "movement_speed_+%_final_while_performing_action")
			s["MovementDuringActionPct"] = max(0, 100+reduction*(1+penalty/100))
		}
	}
}

func actionProtection(r *calculation.Result, rate float64) {
	s := r.Stats
	steps := math.Floor(4/rate + 1e-9)
	for _, key := range []string{"Armour", "Evasion"} {
		v := r.Modifiers.Resolve(key+"PerQuarter", nil).Base
		if v == 0 {
			continue
		}
		amount := r.Modifiers.Resolve(key, nil)
		s[key+"DuringAction"] = math.Floor(s[key] * (1 + steps*v/max(1, 100+amount.Increased)))
	}
	for _, key := range []string{"Life", "Mana"} {
		v := r.Modifiers.Resolve(key+"RecoupPerQuarter", nil).Base
		if v != 0 {
			s[key+"RecoupDuringActionPct"] = steps * v
		}
	}
	if v := r.Modifiers.Resolve("HeavyStunThresholdAction", nil); v.Known {
		s["HeavyStunThresholdDuringAction"] = v.Apply(s["StunThreshold"], modifier.Floor)
	}
	for _, key := range []string{"StunThreshold", "AilmentThreshold"} {
		v := r.Modifiers.Resolve(key+"Action", nil)
		if v.Known {
			s[key+"DuringAction"] = v.Apply(s[key], modifier.Floor)
		}
	}
}

var conditionalOps = map[string]supportOp{
	"support_cast_speed_+%_per_num_unique_spells_cast_in_last_8_seconds":                perCounter("spellsEight", inc("Speed.spell")),
	"support_melee_damage_+%_final_vs_higher_percent_life_target":                       lifeComparison,
	"support_melee_damage_+%_final_vs_lower_percent_life_target":                        lifeComparison,
	"support_far_combat_attack_damage_+%_final_from_distance":                           longshot,
	"support_debilitate_hit_damage_+%_final_max":                                        flat("PoisonHitCap"),
	"support_debilitate_hit_damage_+%_final_per_poison_stack":                           flat("PoisonHitPerStack"),
	"support_attack_skills_elemental_damage_+%_final":                                   more("Damage.elementalAttack"),
	"support_elemental_armament_attack_damage_+%_final_per_elemental_ailment_on_target": attackPerAilment,
	"support_ailment_cooldown_ailment_chance_+%_final":                                  together(more("IgniteChance"), more("ShockChance"), more("PoisonChance"), more("BleedChance")),
	"support_crit_cooldown_crit_chance_+%_final":                                        more("CritChance"),
	"support_surprise_attack_ambushing_critical_strike_chance_+%_final":                 when("ambushing", more("CritChance")),
	"support_surprise_attack_ambushing_critical_strike_multiplier_+%_final":             when("ambushing", more("CritBonus")),
	"support_voranas_siege_hit_damage_+%_final_vs_isolated_enemies":                     when("enemyIsolated", more("Damage.hit")),
	"support_discount_accuracy_rating_+%_final_if_empowered":                            when("empoweredAttack", more("Accuracy")),
	"support_discount_skill_cost_+%_final_if_empowered":                                 when("empoweredAttack", more("SkillCost")),
	"support_attack_damage_spirit_cost_attack_damage_+%_on_low_life":                    when("lowLife", inc("Damage.attack")),
	"mixed_maladies_bleed_effect_+%_final_vs_poisoned":                                  when("enemyPoisoned", more("BleedMagnitude")),
	"mixed_maladies_poison_effect_+%_final_vs_bleeding":                                 when("enemyBleeding", more("PoisonMagnitude")),
	"shock_effect_+%":                  inc("ShockMagnitude"),
	"faster_poison_%_per_current_rage": perCounter("currentRage", inc("PoisonFaster")),
	"support_damage_+%_final_per_crossbow_bolt_reloaded_in_past_4_seconds":                       perCounter("boltsReloadedFour", more("Damage")),
	"support_damage_+%_final_per_crossbow_bolt_reloaded_in_past_8_seconds":                       perCounter("boltsReloadedEight", more("Damage")),
	"support_elemental_damage_+%_final_per_different_elemental_skill_used_in_the_past_8_seconds": perCounter("elementsUsedEight", more("Damage.elemental")),
	"support_combo_finisher_required_number_of_combo_stacks":                                     chargeWindow("FinisherNeed"),
	"support_combo_finisher_damage_+%_final":                                                     flat("FinisherDamage"),
	"skill_maximum_number_of_combo_stacks":                                                       chargeWindow("ComboLimit"),
	"support_culmination_damage_+%_final_per_combo_stack":                                        flat("ComboDamage"),
	"area_of_effect_+%_per_combo_stack":                                                          flat("ComboArea"),
	"support_momentum_distance_travelled_to_gain_momentum":                                       flat("MomentumDistance"),
	"support_momnetum_damage_+%_final_with_momentum":                                             flat("MomentumDamage"),
	"support_deliberation_damage_+%_final":                                                       more("Damage"),
	"support_deliberation_movement_speed_penalty_+%_final_while_performing_action":               flat("ActionPenalty"),
	"support_mobility_damage_+%_final":                                                           more("Damage"),
	"support_mobility_movement_speed_penalty_+%_final_while_performing_action":                   flat("ActionPenalty"),
	"armour_+%_while_performing_action_per_250_ms_attack_time":                                   flat("ArmourPerQuarter"),
	"evasion_+%_while_performing_action_per_250_ms_attack_time":                                  flat("EvasionPerQuarter"),
	"damage_taken_%_recouped_as_life_while_performing_attack_per_250_ms_attack_time":             flat("LifeRecoupPerQuarter"),
	"damage_taken_%_recouped_as_mana_while_performing_spell_per_250_ms_cast_time":                flat("ManaRecoupPerQuarter"),
	"support_steadfast_stun_threshold_+%_final_while_channelling":                                when("channelling", more("StunThresholdAction")),
	"support_steadfast_ailment_threshold_+%_final_while_channelling":                             when("channelling", more("AilmentThresholdAction")),
	"support_unbreakable_light_stun_threshold_+%_final_while_performing_action":                  more("StunThresholdAction"),
	"support_stability_heavy_stun_threshold_+%_final_while_performing_action":                    more("HeavyStunThresholdAction"),
	"ancestral_aid_required_count_of_recent_blocks":                                              blockedBlows,
}

func init() {
	for k, op := range windowOps {
		supportActions[k] = op
	}
	for k, op := range impactOps {
		supportActions[k] = op
	}
	for k, op := range projectileOps {
		supportActions[k] = op
	}
	for k, op := range battlefieldOps {
		supportActions[k] = op
	}
	for k, op := range targetOps {
		supportActions[k] = op
	}
	for k, op := range attackOps {
		supportActions[k] = op
	}
	for k, op := range hazardOps {
		supportActions[k] = op
	}
	for k, op := range controlOps {
		supportActions[k] = op
	}
	for k, op := range paymentOps {
		supportActions[k] = op
	}
	for k, op := range rotationOps {
		supportActions[k] = op
	}
	for k, op := range timedOps {
		supportActions[k] = op
	}
	for k, op := range conditionalOps {
		supportActions[k] = op
	}
}
