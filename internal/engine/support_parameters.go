package engine

import (
	"math"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Каждая операция принадлежит усиленной группе. Параметры, зависящие от
// нескольких строк одной поддержки, вычисляются после чтения всех строк.
var parameterOps = map[string]supportOp{
	"base_warcry_echo_X_times":                                                                              flat("CryRepeats"),
	"support_echoing_cry_area_of_effect_+%_final":                                                           together(more("SkillArea"), flat("EchoArea")),
	"support_echoing_cry_damage_+%_final":                                                                   more("Damage"),
	"support_echoing_cry_warcry_monster_power_+%_final":                                                     flat("CryPowerMore"),
	"warcry_echo_area_of_effect_+%_final_per_repeat":                                                        flat("CryAreaPerEcho"),
	"warcry_echo_delay_ms_from_support":                                                                     flat("CryDelayMS"),
	"support_warcries_empower_x_additional_per_5_total_ice_crystals_or_fragments_destroyed":                 flat("ExertOnIce"),
	"support_warcries_explode_ice_crystals":                                                                 fixed("CryCrystals", 1),
	"support_warcries_detonate_your_ice_fragments":                                                          fixed("CryFragments", 1),
	"hoarfrost_cold_damage_to_deal_per_minute_per_1000_ice_crystal_life":                                    flat("HoarfrostPerMinute"),
	"ice_crystals_are_hoarfrost":                                                                            fixed("ReplaceCrystals", 1),
	"ice_crystal_explosion_impales_X_times_on_hit":                                                          flat("CrystalImpale"),
	"cannot_extract_impale":                                                                                 fixed("NoImpaleExtraction", 1),
	"ice_crystal_explosion_cold_damage_can_impale":                                                          fixed("CrystalColdImpale", 1),
	"impale_visuals_are_ice":                                                                                metric("IceImpaleVisual"),
	"support_creeping_chill_consume_X_power_charges_to_trigger_on_ice_crystals":                             flat("CrystalPowerCost"),
	"support_frozen_fragments_create_ice_fragment_every_X_life_lost":                                        flat("CrystalFragmentLife"),
	"remnants_affect_allies_in_presence_instead":                                                            fixed("RemnantToAllies", 1),
	"support_lineage_remnants_grant_cdr_buff_on_collection":                                                 fixed("RemnantKhatal", 1),
	"on_kill_effect_occur_twice_chance_%_vs_bleeding_enemies":                                               flat("BleedingKillRepeat"),
	"crushing_blow_vs_ignited_and_fully_armour_broken":                                                      fixed("AlignedCrush", 1),
	"intimidate_on_heavy_stun_vs_ignited_and_fully_armour_broken":                                           fixed("AlignedIntimidate", 1),
	"active_skill_show_stars_aligned":                                                                       metric("StarsAlignedMarker"),
	"cascadeable_spells_occur_from_offering":                                                                fixed("OfferingCascade", 1),
	"cascadeable_offering_support_offering_casted_spell_damage_+%_final":                                    flat("OfferingCascadeMore"),
	"support_deaths_fury_gain_x%_of_darkness_consumed_as_rage":                                              together(flat("DarkRagePct"), fixed("UsesRage", 1)),
	"support_dark_torture_darkness_cost":                                                                    flat("DarkAmbushCost"),
	"skill_count_as_consuming_darkness_amount_+%_final":                                                     flat("DarkAmbushMore"),
	"support_trigger_buried_blade_on_hit_%":                                                                 flat("BladeOnHit"),
	"support_trigger_buried_blade_on_hit_base_minimum_interval_ms":                                          flat("BladeInterval"),
	"support_consume_X_frenzy_charge_to_create_chilled_ground_around_buried_blades":                         flat("BladeFrenzy"),
	"support_chilly_blades_chilled_ground_duration_ms":                                                      flat("BladeGroundDuration"),
	"support_chilly_blades_chilled_ground_radius":                                                           flat("BladeGroundRadius"),
	"support_chilly_blade_ground_effect_radius_+%_max":                                                      flat("BladeGrowthLimit"),
	"support_chilly_blade_ground_effect_radius_+%_per_second":                                               flat("BladeGrowthRate"),
	"support_buried_blade_%_damage_to_gain_as_cold_when_consuming_frenzy_charges_for_chilled_ground":        flat("BladeGainCold"),
	"minions_are_gigantic":                                                                                  giganticMinion,
	"support_loyalty_parent_damage_takes_%_from_companion_life":                                             flat("LoyaltyIntercept"),
	"support_trusty_companion_minion_life_+%_final":                                                         more("MinionLife"),
	"loyalty_%_of_redirected_damage_recouped_as_life_for_owner":                                             flat("LoyaltyRecoup"),
	"minion_cathas_brilliance_blind_aura_radius":                                                            flat("CathaBlindRadius"),
	"infernal_legion_minion_burning_effect_radius":                                                          flat("CathaIgniteRadius"),
	"support_minions_ignite_for_%_max_life":                                                                 flat("CathaIgnite"),
	"support_crazed_minions_two_revived_recently_visual":                                                    metric("RevivalSupport"),
	"support_crazed_minions_minion_hit_damage_freeze_multiplier_+%_final_if_revived_recently":               flat("RevivalFreeze"),
	"support_crazed_minions_minion_non_skill_base_physical_damage_%_to_convert_to_cold_if_revived_recently": flat("RevivalConversion"),
	"support_crazed_minions_non_skill_base_all_damage_%_to_gain_as_cold_if_revived_recently":                flat("RevivalCold"),

	"offering_spells_effect_+%":                                                                     flat("OfferingBuffEffect"),
	"support_ablation_offering_skill_damage_+%_final":                                               more("Damage"),
	"recover_%_life_and_mana_per_minute_for_supported_offering_lifetime":                            flat("OfferingRecovery"),
	"supported_offerings_grant_you_a_powercharge_every_x_ms":                                        flat("OfferingPowerIntervalMS"),
	"offering_spells_effect_+%_if_consumed_additional_skeleton":                                     flat("OfferingExtraEffect"),
	"support_danse_macabre_offering_skill_damage_+%_final_if_consumed_additional_skeleton":          atLeastTwoSkeletons,
	"skill_offering_targets_an_additional_skeleton":                                                 flat("OfferingExtraSkeleton"),
	"support_decay_damage_+%_final":                                                                 more("Damage"),
	"support_decay_decay_inflicted_+%_final":                                                        more("DecayInflicted"),
	"gain_X_life_flask_charges_on_using_corpse":                                                     perCounter("corpsesUsed", metric("CorpseLifeFlaskCharges")),
	"gain_X_mana_flask_charges_on_using_corpse":                                                     perCounter("corpsesUsed", metric("CorpseManaFlaskCharges")),
	"support_glory_required_+%_final":                                                               more("BannerCost"),
	"support_tempered_valour_%_armour_to_apply_to_elemental_damage":                                 flat("BannerElementalArmour"),
	"support_tempered_valour_deflection_rating_%_of_evasion_rating":                                 flat("BannerDeflection"),
	"support_tempered_valour_banner_applies_%_elemental_exposure_per_1000_armour":                   flat("BannerExposure"),
	"base_ward_cost_+_%_of_maximum_ward":                                                            flat("MaxWardCostPct"),
	"added_physical_damage_%_ward_cost":                                                             flat("WardPhysical"),
	"added_cold_damage_%_ward_cost":                                                                 flat("WardCold"),
	"physical_damage_can_freeze":                                                                    flat("PhysicalFreeze"),
	"support_mhachas_guidance_maximum_life_+%_final":                                                more("SupportedTotemLife"),
	"support_mhachas_guidance_totems_regenerate_%_life_per_minute_while_in_owners_presence":         flat("TotemPresenceRegen"),
	"support_mhachas_guidance_damage_removed_from_supported_totems_in_presence_before_life_or_es_%": flat("TotemPresenceRemoval"),
	"base_mana_cost_efficiency_+%_if_used_mana_flask_in_past_8_seconds":                             when("manaFlaskUsed", inc("ManaCostEfficiency")),
	"support_uhtreds_chalice_damage_+%_final_if_used_life_flask_in_past_8_seconds":                  when("lifeFlaskUsed", more("Damage")),
	"support_uhtreds_chalice_buff_on_skill_use_duration_ms_per_1000_ms_cooldown":                    flat("ChaliceDurationMS"),
	"support_storm_base_movement_speed":                                                             flat("StormSpeed"),
	"support_storm_skill_limit_+":                                                                   flat("ExtraStorms"),
	"support_approaching_storms_movement_speed_+%_final":                                            more("StormSpeed"),
	"support_approaching_storms_area_of_effect_+%_final":                                            more("SkillArea"),
	"storm_skills_spawn_at_initiator_location":                                                      flat("StormFromCaster"),
	"self_targeted_storm_skills_target_a_location_instead":                                          flat("StormTargetable"),
	"skill_area_of_effect_+%_from_storm_current_lifetime_cap":                                       flat("StormAreaCap"),
	"skill_area_of_effect_+%_per_second_of_storm_current_lifetime_up_to_cap":                        flat("StormAreaSecond"),
	"support_uhtred_damage_+%_final_per_different_cooldown_skill_in_last_8_seconds":                 perCounter("differentCooldownSkills", more("Damage")),
	"added_cooldown_count_if_not_instant":                                                           flat("ExtraCooldownUses"),
	"support_buried_blade_fountain_melee_weapon_damage_+%_final":                                    flat("BladeFontDamage"),
	"buried_blade_damage_font_radius":                                                               flat("BladeFontRadius"),
	"entering_readied_stance_guard_duration_X_ms":                                                   flat("ReadiedGuardMS"),
	"gain_%_of_maximum_life_as_guard_on_entering_readied_stance":                                    flat("ReadiedLifeGuard"),
	"gain_X_guard_on_entering_readied_stance":                                                       flat("ReadiedGuard"),
	"support_next_skill_used_from_readied_gains_area_of_effect_+%":                                  flat("ReadiedArea"),
	"apply_X_armour_break_to_targets_when_applying_parry_with_supported_skills":                     flat("ParryBreak"),
	"chilled_ground_applies_%_freeze_multiplier_taken":                                              flat("GroundFreezeThresholdPct"),
	"support_winterblast_chill_effect_+%_final":                                                     more("ChillEffect"),
	"support_sacrificial_lamb":                                                                      flat("MinionsAsCorpses"),
	"sacrificial_lamb_minion_always_detonatable":                                                    flat("DetonatableMinions"),
	"support_sacrificial_lamb_base_radius":                                                          flat("MinionCorpseRadius"),
	"companion_deflection_rating_+_per_10_summoner_deflection_rating":                               flat("CompanionShareDeflection"),
	"companion_evasion_rating_+_per_10_summoner_evasion_rating":                                     flat("CompanionShareEvasion"),
	"companions_are_gigantic":                                                                       together(metric("GiganticCompanions"), giganticMinion),
	"companion_tangmazu_thurible_visual_effect":                                                     metric("ThuribleVisual"),
	"minion_critical_strike_chance_+%_per_recent_attack_crit_cap":                                   flat("ViridisChanceCap"),
	"minion_critical_strike_chance_+%_per_recent_attack_crit_up_to_cap":                             flat("ViridisChance"),
	"minion_critical_strike_multiplier_+_per_recent_attack_crit_cap":                                flat("ViridisBonusCap"),
	"minion_critical_strike_multiplier_+_per_recent_attack_crit_up_to_cap":                          flat("ViridisBonus"),
}

func atLeastTwoSkeletons(a supportAction, value float64) {
	if a.input("offeringSkeletons") >= 2 {
		more("Damage")(a, value)
	}
}
func applySupportParameters(m build.Model, r *calculation.Result) {
	a := supportAction{m, r, "support.conditions"}
	b := func(key string) float64 { return r.Modifiers.Resolve(key, nil).Base }
	s := a.r.Stats
	if pct := b("MaxWardCostPct"); pct > 0 {
		a.wardDamage(b, pct)
	}
	if b("StormSpeed")+b("StormAreaCap") > 0 {
		a.stormParameters(b)
	}
	if b("TotemPresenceRemoval") > 0 && a.m.Config["totemOutsidePresence"].Value != "true" {
		s["TotemPresenceLifePerSecond"] = s["TotemMaximumLife"] * b("TotemPresenceRegen") / 6000
		s["TotemHitAfterRemoval"] = a.input("totemIncomingHit") * max(0, 1-b("TotemPresenceRemoval")/100)
	}
	if b("GroundFreezeThresholdPct") != 0 && a.m.Config["enemyOnChilledGround"].Value == "true" {
		factor := max(.01, 1+b("GroundFreezeThresholdPct")/100)
		more("FreezeBuildup")(a, 100/factor-100)
	}
	if b("MinionSplash") > 0 {
		// KeywordPopups.MeleeSplash. Дополнительное попадание затрагивает только соседей.
		area := r.Modifiers.Resolve("MinionArea", nil).Apply(1, modifier.Exact)
		s["MinionSplashRadiusMetres"] = 1.5 * math.Sqrt(max(0, area))
		assumption(r, "minion.splash", "Удар по площади поражает только другие цели. Показан радиус, урон соседям не входит в урон по основной цели.")
	}
	a.stanceParameters(b)
	a.allyParameters(b)
}

func (a supportAction) wardDamage(b func(string) float64, pct float64) {
	s := a.r.Stats
	cost := math.Floor(s["MaxRunicWard"] * pct / 100)
	s["WardCost"] += cost
	for _, element := range []string{"Physical", "Cold"} {
		amount := cost * b("Ward"+element) / 100
		if amount <= 0 {
			continue
		}
		s["WardAdded"+element] = amount
		flat("AddedMin."+strings.ToLower(element))(a, amount)
		flat("AddedMax."+strings.ToLower(element))(a, amount)
	}
	if s["MaxRunicWard"] == 0 {
		diagnostic(a.r, "info", a.source, "Максимум рунической защиты равен нулю. Дополнительный урон от её расхода не начислен.")
	}
}

func (a supportAction) stormParameters(b func(string) float64) {
	s := a.r.Stats
	seconds := a.input("stormAge")
	pct := min(b("StormAreaCap"), math.Floor(seconds)*b("StormAreaSecond"))
	inc("SkillArea")(a, pct)
	s["StormAreaGainPct"] = pct
	s["StormRadiusMultiplier"] = math.Sqrt(max(0, a.r.Modifiers.Resolve("SkillArea", nil).Apply(1, modifier.Exact)))
	s["StormLimitBonus"] = b("ExtraStorms")
	if b("StormFromCaster") > 0 {
		speed := a.r.Modifiers.Resolve("StormSpeed", nil).Apply(0, modifier.Exact) / 10
		s["StormSpeedMetres"] = speed
		s["StormTravelMetres"] = min(seconds*speed, a.input("stormDistance"))
		if speed > 0 && b("StormTargetable") > 0 {
			s["StormArrivalSeconds"] = a.input("stormDistance") / speed
		}
	}
}

func (a supportAction) stanceParameters(b func(string) float64) {
	s := a.r.Stats
	if b("ReadiedGuardMS") > 0 {
		s["ReadiedGuardDuration"] = b("ReadiedGuardMS") / 1000
		s["GuardOnReadied"] = math.Floor(b("ReadiedGuard") + s["Life"]*b("ReadiedLifeGuard")/100)
	}
	if b("ReadiedArea") > 0 {
		s["ReadiedRadiusMultiplier"] = math.Sqrt(1 + b("ReadiedArea")/100)
		if a.m.Config["fromReadiedStance"].Value == "true" {
			inc("SkillArea")(a, b("ReadiedArea"))
		}
	}
	if b("ParryBreak") > 0 {
		s["ArmourBrokenOnParry"] = a.r.Modifiers.Resolve("ArmourBreak", nil).Apply(b("ParryBreak"), modifier.Exact)
	}
	if b("BladeFontRadius") > 0 {
		s["BuriedBladeAuraMetres"] = b("BladeFontRadius") / 10
		s["InBladeFontMeleeMultiplier"] = 1 + b("BladeFontDamage")/100
	}
}

func (a supportAction) allyParameters(b func(string) float64) {
	s := a.r.Stats
	if b("MinionsAsCorpses") > 0 {
		s["MinionCorpseRadiusMetres"] = b("MinionCorpseRadius") / 10
		s["MinionsUsableAsCorpses"] = min(a.input("nearbySacrificialMinions"), a.input("corpsesUsed"))
		if b("DetonatableMinions") > 0 {
			s["DetonatableMinions"] = a.input("nearbySacrificialMinions")
		}
	}
	if b("CompanionShareEvasion") > 0 {
		for _, key := range []string{"Deflection", "Evasion"} {
			s["CompanionAdded"+key] = math.Floor(s[key]/10) * b("CompanionShare"+key)
		}
	}
	if b("ViridisChance") > 0 {
		n := a.input("recentAttackCriticals")
		s["ViridisCritChancePct"] = min(b("ViridisChanceCap"), n*b("ViridisChance"))
		s["ViridisCritBonus"] = min(b("ViridisBonusCap"), n*b("ViridisBonus"))
		inc("MinionCritChance")(a, s["ViridisCritChancePct"])
		flat("MinionCritBonus")(a, s["ViridisCritBonus"])
	}
}
