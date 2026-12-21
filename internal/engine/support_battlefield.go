package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"math"
)

// Радиусы клиента указаны в десятых долях метра. Число соседей и факт
// попадания по ним не увеличивают урон по исходной цели.
var battlefieldOps = map[string]supportOp{
	"font_of_blood_radius": fontRadius("Blood"),
	"font_of_mana_radius":  fontRadius("Mana"),
	"font_of_anger_radius": fontRadius("Anger"),
	"allies_in_font_of_blood_radius_leech_%_of_my_physical_damage_as_life":                    metric("FontOfBloodPct"),
	"allies_in_font_of_mana_radius_leech_%_of_my_physical_damage_as_mana":                     metric("FontOfManaPct"),
	"allies_in_font_of_anger_radius_non_skill_base_all_damage_%_to_gain_as_fire_with_attacks": metric("FontOfAngerPct"),
	"support_hardy_totems_trigger_splinter_explosion_on_death_chance_%":                       metric("TotemDeathChancePct"),
	"supported_by_greatwood": flat("Greatwood"),
	"support_greatwood_maximum_number_of_active_totems_in_radius_for_effects":   flat("GreatwoodLimit"),
	"support_greatwood_number_of_active_totems_in_base_radius_to_track":         flat("GreatwoodRadius"),
	"support_greatwood_life_regeneration_rate_per_minute_%_per_totem_in_radius": flat("GreatwoodRegen"),
	"area_of_effect_+%_per_totem_in_radius_from_support_greatwood":              flat("GreatwoodArea"),
	"damage_+%_final_per_totem_in_radius_from_support_greatwood":                flat("GreatwoodDamage"),
	"support_greatwood_maximum_life_+%_final":                                   more("SupportedTotemLife"),
	"totem_duration_+%": inc("SkillDuration"),
	"totem_skill_skill_speed_+%_from_totem_current_lifetime_cap":                flat("TotemSpeedCap"),
	"totem_skill_skill_speed_+%_per_second_of_totem_current_lifetime_up_to_cap": flat("TotemSpeedPerSecond"),
	"support_splinter_totem_X_times":                                            flat("TotemSplits"),
	"support_splinter_totem_area_of_effect_+%_final_each_splinter":              flat("TotemSplitArea"),
	"support_splinter_totem_damage_+%_final_each_splinter":                      flat("TotemSplitDamage"),
	"support_splinter_totem_splinter_after_X_actions":                           flat("TotemSplitAfter"),
	"number_of_totems_allowed_is_1":                                             metric("TotemLimit"),
	"base_debuff_slow_magnitude_+%":                                             inc("SupportSlow"),
	"ground_effect_duration_+%":                                                 inc("SupportGroundDuration"),
	"ground_effects_cannot_trigger":                                             flat("GroundNoTrigger"),
	"ground_effects_apply_cooldown_speed_+%_final":                              more("GroundEnemyCooldown"),
	"support_ground_effect_radius_+%_final_per_second":                          flat("GroundGrowth"),
	"support_ground_effect_radius_+%_final_per_second_max":                      flat("GroundGrowthCap"),
	"chilling_ice_create_chilled_ground_on_freeze_base_duration_ms":             flat("ChilledGroundMS"),
	"chilling_ice_freezing_area_base_radius":                                    metres("ChilledGroundRadius"),
	"support_ignite_proliferation_radius":                                       metres("IgniteSpreadRadius"),
	"shock_nearby_enemy_base_area_of_effect_radius":                             metres("ShockSpreadRadius"),
	"support_%_chance_to_shock_nearby_enemy_on_shock":                           flat("ShockSpreadChance"),
	"transfer_hexes_to_X_nearby_enemies_on_kill":                                flat("HexTransferLimit"),
	"support_holy_descent_consecrated_ground_base_duration_ms":                  flat("ConsecratedMS"),
	"support_holy_descent_consecrated_ground_on_landing_radius":                 metres("ConsecratedGroundRadius"),
	"support_holy_descent_consecrated_ground_on_landing":                        flat("ConsecratedLanding"),
	"support_shocking_leap_shocked_ground_duration_ms":                          flat("ShockedGroundMS"),
	"support_shocking_leap_shocked_ground_radius":                               metres("ShockedGroundRadius"),
	"support_shocking_leap_create_shocked_ground_on_leap":                       flat("ShockLanding"),
	"support_totem_life_+%_final":                                               more("SupportedTotemLife"),
	"totem_elemental_resistance_%":                                              flat("SupportedTotemResist"),
	"totem_maximum_all_elemental_resistances_%":                                 flat("SupportedTotemCap"),
	"summon_totem_cast_speed_+%":                                                inc("SupportedPlacementSpeed"),
	"totem_skill_attack_speed_+%":                                               inc("SupportedTotemAttack"),
	"totem_skill_cast_speed_+%":                                                 inc("SupportedTotemCast"),
	"chance_%_to_create_additional_remnant":                                     flat("RemnantExtraChance"),
	"remnant_delay_X_ms":                                                        flat("RemnantDelayMS"),
	"remnant_effect_+%":                                                         inc("RemnantEffect"),
	"base_chance_to_not_consume_corpse_%":                                       flat("PreserveCorpse"),
	"support_number_of_additional_uses_before_expiry":                           flat("AdditionalObjectUses"),
	"branching_fissure_area_of_effect_+%_final":                                 more("BranchArea"),
	"branching_fissure_damage_+%_final":                                         more("BranchDamage"),
	"number_of_branching_fissures":                                              flat("BranchCount"),
	"support_icicle_ice_crystal_maximum_life_+%_final":                          more("CrystalLife"),
	"support_glacier_ice_crystal_maximum_life_+%_final":                         more("CrystalLife"),
	"support_hide_of_helbrym_gain_guard_from_%_of_damage_taken":                 flat("GuardFromDamage"),
	"support_hide_of_helbrym_gain_rage_from_%_of_damage_taken":                  flat("RageFromDamage"),
	"support_hide_of_helbrym_guard_duration_ms":                                 flat("GuardDurationMS"),
	"support_hide_of_helbrym_soak_duration_ms":                                  flat("SoakDurationMS"),
	"support_no_energy_shield_recharge_delay_for_duration_ms_on_stunned":        flat("BarrierMS"),
	"guard_on_stun_guard_duration_ms":                                           flat("StunGuardMS"),
	"gain_X_guard_on_heavy_stun":                                                when("enemyHeavyStunned", flat("HeavyStunGuard")),
	"gain_X_guard_on_stun":                                                      when("enemyStunned", flat("LightStunGuard")),
	"support_ice_bite_base_buff_duration":                                       flat("BiteMS"),
	"support_ice_bite_buff_grant_%_added_cold_attack_damage":                    flat("BiteCold"),
	"support_ice_bite_vs_unique_buff_duration_+%_final":                         more("BiteUnique"),
	"support_hinder_dots_also_apply_hinder":                                     flat("HinderingDot"),
	"support_chaotic_freeze_dots_allow_enemies_to_be_frozen_by_chaos_damage":    flat("FreezeDot"),
}

func battlefieldConditions(a supportAction, b func(string) float64) {
	s := a.r.Stats
	scale := func(name string, v float64) float64 { return a.r.Modifiers.Resolve(name, nil).Apply(v, modifier.Exact) }
	if v := a.r.Modifiers.Resolve("SupportSlow", nil); v.Known {
		s["SlowMagnitudeMultiplier"] = v.Apply(1, modifier.Exact)
		s["EnemySlowPct"] = min(100, v.Apply(a.input("baseSlowPct"), modifier.Exact))
	}
	if b("RemnantExtraChance") > 0 || b("RemnantDelayMS") > 0 {
		s["ExpectedRemnants"] = a.input("remnantsCreated") * (1 + min(1, b("RemnantExtraChance")/100))
		s["RemnantDelaySeconds"] = b("RemnantDelayMS") / 1000
		s["RemnantEffectMultiplier"] = scale("RemnantEffect", 1)
		s["CollectibleRemnantEffect"] = 0
		if a.input("remnantAge") >= s["RemnantDelaySeconds"] {
			s["CollectibleRemnantEffect"] = s["ExpectedRemnants"] * s["RemnantEffectMultiplier"]
		}
	}
	if b("PreserveCorpse") > 0 {
		s["ExpectedCorpsesSpent"] = a.input("corpsesUsed") * max(0, 1-b("PreserveCorpse")/100)
	}
	if b("AdditionalObjectUses") > 0 {
		s["ObjectUsesBeforeExpiry"] = a.input("objectUses") + b("AdditionalObjectUses")
	}
	if b("BranchCount") > 0 {
		s["BranchingFissures"] = b("BranchCount")
		s["BranchRadiusMultiplier"] = math.Sqrt(max(0, scale("BranchArea", 1)))
		s["BranchDamageMultiplier"] = scale("BranchDamage", 1)
		assumption(a.r, a.source, "Боковые разломы показаны отдельно. Их пересечение с основной целью не предполагается.")
	}
	if a.r.Modifiers.Resolve("CrystalLife", nil).Known {
		s["IceCrystalLife"] = scale("CrystalLife", a.input("baseCrystalLife"))
		s["IceCrystalLifeMultiplier"] = scale("CrystalLife", 1)
	}
	totemConditions(a, b)
	groundConditions(a, b)
	guardConditions(a, b)
}

// Соседние тотемы задаются на момент залпа. Число установок за бой
// не показывает, сколько тотемов одновременно находится в радиусе.
func greatwood(a supportAction, b func(string) float64) {
	s := a.r.Stats
	n := min(b("GreatwoodLimit"), max(0, math.Floor(a.input("nearbyAlliedTotems"))))
	s["NearbyAlliedTotems"] = n
	s["TotemAllyRadiusMetres"] = b("GreatwoodRadius") / 10
	s["TotemDamageMorePct"] = n * b("GreatwoodDamage")
	s["TotemAreaIncreasePct"] = n * b("GreatwoodArea")
	s["TotemLifeRegenPctPerSecond"] = n * b("GreatwoodRegen") / 60
	life := a.r.Modifiers.Resolve("SupportedTotemLife", nil).Apply(a.input("baseTotemLife"), modifier.Exact)
	if life > 0 {
		s["TotemLifeRegenPerSecond"] = life * s["TotemLifeRegenPctPerSecond"] / 100
	}
	more("Damage")(a, s["TotemDamageMorePct"])
	inc("SkillArea")(a, s["TotemAreaIncreasePct"])
}

func totemConditions(a supportAction, b func(string) float64) {
	s := a.r.Stats
	has := func(k string) bool { return a.r.Modifiers.Resolve(k, nil).Known }
	scale := func(k string, x float64) float64 { return a.r.Modifiers.Resolve(k, nil).Apply(x, modifier.Exact) }
	if has("SupportedTotemLife") {
		s["TotemLifeMultiplier"] = scale("SupportedTotemLife", 1)
		s["TotemMaximumLife"] = scale("SupportedTotemLife", a.input("baseTotemLife"))
	}
	if has("Greatwood") {
		greatwood(a, b)
	}
	if has("SupportedTotemResist") || has("TotemResistMax") {
		cap := min(90, 75+b("SupportedTotemCap")+b("TotemResistMax"))
		raw := a.input("baseTotemResist") + b("SupportedTotemResist")
		s["TotemMaxElementalResist"] = cap
		s["TotemEffectiveElementalResist"] = min(raw, cap)
		s["TotemOvercap"] = max(0, raw-cap)
	}
	if has("SupportedPlacementSpeed") {
		s["TotemPlacementMultiplier"] = 1 / scale("SupportedPlacementSpeed", 1)
		s["TotemPlacementSeconds"] = a.input("baseTotemPlacement") * s["TotemPlacementMultiplier"]
		base := configured(a.m, "baseTotemSpeed", 100)
		s["TotemAttackSpeedPct"] = scale("SupportedTotemAttack", base)
		s["TotemCastSpeedPct"] = scale("SupportedTotemCast", base)
	}
}

func groundConditions(a supportAction, b func(string) float64) {
	s := a.r.Stats
	duration := a.r.Modifiers.Resolve("SupportGroundDuration", nil)
	if duration.Known || b("GroundGrowth") > 0 {
		seconds := duration.Apply(a.input("baseGroundSeconds"), modifier.Exact)
		s["GroundDurationMultiplier"] = duration.Apply(1, modifier.Exact)
		s["GroundDurationSeconds"] = seconds
		age := max(0, a.input("groundAge"))
		growth := min(b("GroundGrowthCap"), b("GroundGrowth")*math.Floor(age))
		s["GroundRadiusMetres"] = a.input("baseGroundRadius") * (1 + growth/100)
		s["GroundCanTrigger"] = 1 - b("GroundNoTrigger")
		if seconds > age {
			s["GroundRemainingSeconds"] = seconds - age
			s["EnemyGroundCooldownSpeedPct"] = a.r.Modifiers.Resolve("GroundEnemyCooldown", nil).Apply(100, modifier.Exact)
		}
	}
	area := math.Sqrt(max(0, a.r.Modifiers.Resolve("SkillArea", nil).Apply(1, modifier.Exact)))
	for _, k := range []string{"ChilledGroundRadius", "IgniteSpreadRadius", "ShockSpreadRadius", "ShockedGroundRadius", "ConsecratedGroundRadius"} {
		if s[k] > 0 {
			s[k] *= area
		}
	}
	if b("ShockSpreadChance") > 0 {
		s["ExpectedShockTransfers"] = min(1, a.input("nearbyEnemies")) * a.input("shocksInflicted") * b("ShockSpreadChance") / 100
	}
	if b("HexTransferLimit") > 0 {
		s["HexTransfersPerKill"] = min(b("HexTransferLimit"), a.input("nearbyEnemies"))
	}
	for _, k := range []string{"ChilledGround", "ShockedGround", "Consecrated"} {
		if v := b(k + "MS"); v > 0 {
			s[k+"Seconds"] = duration.Apply(v/1000, modifier.Exact)
		}
	}
}

func guardConditions(a supportAction, b func(string) float64) {
	s := a.r.Stats
	if b("SoakDurationMS") > 0 {
		s["SoakSeconds"] = b("SoakDurationMS") / 1000
		s["GuardAfterSoak"] = a.input("damageDuringSoak") * b("GuardFromDamage") / 100
		s["RageAfterSoak"] = math.Floor(a.input("damageDuringSoak") * b("RageFromDamage") / 100)
		s["SoakGuardSeconds"] = b("GuardDurationMS") / 1000
	}
	if b("StunGuardMS") > 0 {
		s["GuardOnStun"] = max(b("LightStunGuard"), b("HeavyStunGuard"))
		s["GuardOnStunSeconds"] = b("StunGuardMS") / 1000
	}
	if b("BarrierMS") > 0 {
		s["RechargeBypassSeconds"] = b("BarrierMS") / 1000
	}
}
