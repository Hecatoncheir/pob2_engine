package engine

import (
	"maps"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Правило опирается на идентификатор параметра GGG, а не на название камня.
// Числа читаются с фактического уровня. Неразобранные флаги, дополнительные
// части и срабатывания не должны исчезать из отчёта после разбора одной строки.
type supportAction struct {
	m      build.Model
	r      *calculation.Result
	source string
}

type supportOp func(supportAction, float64)

func effect(stat, kind string) supportOp {
	return func(a supportAction, v float64) { a.r.Modifiers.Add(stat, kind, v, a.source) }
}
func flat(stat string) supportOp { return effect(stat, modifier.Base) }
func inc(stat string) supportOp  { return effect(stat, modifier.Increase) }
func more(stat string) supportOp { return effect(stat, modifier.More) }
func metric(key string) supportOp {
	return func(a supportAction, v float64) { a.r.Stats[key] += v }
}
func fixed(key string, value float64) supportOp {
	return func(a supportAction, _ float64) { a.r.Modifiers.Add(key, modifier.Base, value, a.source) }
}
func together(ops ...supportOp) supportOp {
	return func(a supportAction, v float64) {
		for _, op := range ops {
			op(a, v)
		}
	}
}
func when(keys string, op supportOp) supportOp {
	return func(a supportAction, v float64) {
		for _, k := range strings.Fields(keys) {
			if a.m.Config[k].Value == "true" {
				op(a, v)
				return
			}
		}
	}
}
func (a supportAction) input(key string) float64 { return configured(a.m, key, 0) }

var supportActions = map[string]supportOp{
	"chance_%_to_gain_abyssal_modifier_for_20_sec_on_cull":                   amanamuTithe,
	"projectile_randomly_fork_chain_or_pierce":                               gambleshot,
	"overflowing_channel_support_area_of_effect_+%":                          inc("SkillArea"),
	"support_overflowing_channel_become_prepared_after_X_ms_of_channel_time": metric("OverchannelThresholdMS"),
	"support_overflowing_channel_damage_+%_final":                            metric("OverchannelMorePct"),
	"minion_melee_splash":                                                    flat("MinionSplash"),
	"minion_skill_area_of_effect_+%":                                         inc("MinionArea"),
	"base_chance_to_freeze_%":                                                directFreeze,
	"base_freezing_enemy_chills_enemies_in_radius":                           spreadChill,
	"support_consume_X_endurance_charges_on_use":                             flat("JaggedCost"),
	"support_create_jagged_ground_if_consumed_endurance_charge":              flat("JaggedOnCharge"),
	"support_jagged_ground_base_duration_ms":                                 flat("JaggedSlamMS"),
	"aftershocks_create_jagged_ground":                                       flat("JaggedAftershock"),
	"can_create_jagged_ground":                                               flat("CreatesJagged"),
	"jagged_ground_enemy_damage_taken_+%":                                    flat("UnstableGround"),

	"trigger_spiked_gauntlets_for_X_hits_after_thorns_trigger":                                      flat("QuillHits"),
	"deal_thorns_damage_on_hit_for_X_hits_after_thorns_trigger":                                     flat("BarbsHits"),
	"deal_thorns_damage_twice_on_hit_for_X_hits_after_thorns_trigger":                               flat("DoubleBarbsHits"),
	"gain_X_perfection_on_successful_perfect_timing":                                                flat("GainPerfection"),
	"support_increased_armour_break_armour_break_amount_+%_final":                                   more("ArmourBreak"),
	"support_demolisher_physical_damage_taken_+%_on_fully_armour_breaking_up_to_20%":                flat("SmeltingOnBreak"),
	"skill_consume_frenzy_charge_to_armour_break_for_%_of_physical_damage":                          flat("FrenzyBreak"),
	"armour_break_for_%_of_poison_damage_over_poison_duration":                                      flat("PoisonBreak"),
	"final_strike_apply_X_armour_break_on_hit":                                                      flat("FinalStrikeBreak"),
	"support_knights_ferocity_crush_on_hit_ms":                                                      flat("CrushMS"),
	"crushed_target_%_physical_damage_taken_as_armour_break":                                        flat("CrushBreak"),
	"freeze_applies_%_physical_damage_taken_as_armour_break":                                        flat("FrozenBreak"),
	"support_break_%_armour_on_freeze_or_electrocute":                                               flat("ImmobiliseBreak"),
	"fully_broken_armour_and_sundered_armour_you_inflict_also_applies_to_cold_damage":               flat("BreakCold"),
	"fully_broken_armour_and_sundered_armour_you_inflict_also_applies_to_cold_and_lightning_damage": together(flat("BreakCold"), flat("BreakLightning")),
	"consume_%_of_maximum_mana_flask_charges_on_skill_use":                                          flat("ConsumeManaFlaskPct"),
	"consume_%_of_maximum_life_flask_charges_on_skill_use":                                          flat("ConsumeLifeFlaskPct"),
	"gain_%_damage_as_lighting_per_mana_flask_charge_consumed":                                      flat("LightningPerFlaskCharge"),
	"support_concoct_bleed_effect_+%_final_per_life_flask_charge_consumed":                          flat("BleedPerFlaskCharge"),
	"base_cooldown_speed_+%_final":                                                                  more("CooldownRecovery"),
	"support_double_number_of_cooldown_uses":                                                        flat("DoubleCooldownUses"),
	"restore_%_life_on_skill_use_per_1000_ms_cooldown":                                              flat("RecoverPerCooldown"),
	"ancestral_slam_interval_duration":                                                              flat("AncestorInterval"),
	"ancestral_call_spirit_strike_interval_ms":                                                      flat("AncestorInterval"),
	"support_ancestral_slam_big_hit_max_count":                                                      metric("AncestorHits"),
	"support_ancestral_call_strike_is_ancestral_boosted":                                            metric("AncestorStrike"),
	"double_ancestral_boost_effect":                                                                 flat("DoubleAncestor"),
	"strikes_are_ancestrally_boosted":                                                               flat("AlwaysAncestral"),
	"support_ancestral_call_damage_+%_final":                                                        more("Damage"),
	"non_skill_base_all_damage_%_to_gain_as_fire":                                                   flat("GainFire"),
	"non_skill_base_all_damage_%_to_gain_as_cold":                                                   flat("GainCold"),
	"non_skill_base_all_damage_%_to_gain_as_lightning":                                              flat("GainLightning"),
	"non_skill_base_all_damage_%_to_gain_as_physical":                                               flat("GainPhysical"),
	"non_skill_base_all_damage_%_to_gain_as_chaos":                                                  flat("GainChaos"),
	"gain_%_of_damage_as_physical_per_20_life_cost_up_to_40_%":                                      flat("PhysicalPerLifeCost"),
	"support_cold_and_lightning_damage_+%_final":                                                    together(more("Damage.cold"), more("Damage.lightning")),
	"support_fire_and_lightning_damage_+%_final":                                                    together(more("Damage.fire"), more("Damage.lightning")),
	"support_cold_and_fire_damage_+%_final":                                                         together(more("Damage.cold"), more("Damage.fire")),
	"support_steel_infusion_elemental_damage_+%_final":                                              more("Damage.elemental"),
	"support_brutality_physical_damage_+%_final":                                                    more("Damage.physical"),
	"deal_no_elemental_damage":                                                                      prohibit("elemental"),
	"base_deal_no_chaos_damage":                                                                     prohibit("chaos"),
	"all_damage_gained_as_cold_instead":                                                             flat("GainAsColdInstead"),
	"non_skill_base_all_damage_%_to_gain_as_fire_with_attacks_vs_burning_enemies":                   when("enemyIgnited enemyBurning", flat("GainFire")),
	"never_ignite":          flat("CannotIgnite"),
	"never_shock":           flat("CannotShock"),
	"cannot_cause_bleeding": flat("CannotBleed"),
	"support_executioner_damage_vs_enemies_on_low_life_+%_final":            when("enemyLowLife", more("Damage.hit")),
	"support_executioner_damage_+%_final_while_on_low_life":                 when("lowLife", more("Damage")),
	"support_unseen_critical_damage_multiplier_+%_final_vs_blinded_enemies": when("enemyBlinded", more("CritBonus")),
	"support_unseen_critical_strike_chance_+%_final_vs_blinded_enemies":     when("enemyBlinded", more("CritChance")),
	"cannot_inflict_blind":                                                                              flat("CannotBlind"),
	"critical_strike_chance_+%_vs_immobilised_enemies":                                                  when("enemyFrozen enemyPinned enemyElectrocuted", inc("CritChance")),
	"support_additional_accurary_rating_+%_final":                                                       more("Accuracy"),
	"cannot_miss_against_full_life_enemies":                                                             when("enemyFullLife", flat("AlwaysHit")),
	"bleed_chance_+%_vs_full_life_enemy":                                                                when("enemyFullLife", flat("BleedChance")),
	"attack_damage_is_lucky_if_surrounded":                                                              when("surrounded", fixed("LuckyHitChance", 100)),
	"skills_are_usable_without_mana_cost_while_surrounded":                                              when("surrounded", flat("NoManaCost")),
	"base_mana_cost_efficiency_+%":                                                                      inc("ManaCostEfficiency"),
	"support_spell_damage_+%_final_while_above_90%_maximum_mana":                                        flat("ZenithDamage"),
	"base_skill_cost_life_instead_of_mana_%":                                                            flat("LifeInstead"),
	"blood_magic_skill_life_cost_+%_final":                                                              more("SkillLifeCost"),
	"sacrifice_%_life_on_skill_use":                                                                     flat("SacrificeLifePct"),
	"support_retreating_assault_melee_damage_+%_final":                                                  more("Damage.melee"),
	"support_retreating_assault_projectile_damage_+%_final_if_melee_hit_in_past_8_seconds":              when("meleeHitLastEight meleeHitRecently", more("Damage.projectile")),
	"support_retreating_assault_projectile_damage_+%_final_if_melee_hit_in_past_4_seconds":              when("meleeHitRecently", more("Damage.projectile")),
	"support_advancing_assault_projectile_damage_+%_final":                                              more("Damage.projectile"),
	"support_advancing_assault_melee_damage_+%_final_if_projectile_attack_damage_hit_in_past_8_seconds": when("projectileHitLastEight projectileHitRecently", more("Damage.melee")),
	"support_advancing_assault_melee_damage_+%_final_if_projectile_attack_damage_hit_in_past_4_seconds": when("projectileHitRecently", more("Damage.melee")),
	"support_elemental_assault_melee_damage_+%_final_per_elemental_ailment_on_target":                   perAilment,
	"cannot_inflict_elemental_ailments":                                                                 noElements,
	"support_hourglass_display_cooldown_time_ms":                                                        hourglass,
	"support_hourglass_damage_+%_final":                                                                 more("Damage"),
	"base_skill_area_of_effect_+%":                                                                      inc("SkillArea"),
	"support_reach_accuracy_within_2m_+%_final":                                                         nearAccuracy,
	"support_empowered_damage_+%_final":                                                                 when("empoweredAttack", more("Damage")),
	"slam_aftershock_chance_%":                                                                          flat("AftershockChance"),
	"chance_to_aftershock_+%_per_250_ms_attack_time":                                                    flat("AftershockPerQuarter"),
	"base_cooldown_speed_+%":                                                                            inc("CooldownRecovery"),
	"grenade_skill_cooldown_speed_+%":                                                                   inc("CooldownRecovery"),
	"grenade_skill_%_chance_to_explode_twice":                                                           flat("DoubleGrenadeChance"),
	"skill_detonation_time_+%":                                                                          inc("GrenadeDelay"),
	"support_fast_forward_detonation_time_+%_final":                                                     more("GrenadeDelay"),
	"support_short_fuse_damage_+%_final":                                                                more("Damage"),
	"support_long_fuse_detonation_damage_+%_final":                                                      more("Damage"),
	"grenade_skill_does_not_bounce_off_ground":                                                          metric("GrenadeStopsOnImpact"),
	"grenade_hit_damage_+%_final_per_500_ms_stopped_cap":                                                metric("StoppedGrenadeCap"),
	"grenade_hit_damage_+%_final_per_500_ms_stopped_up_to_cap":                                          metric("StoppedGrenadePerStep"),
	"reload_speed_+%":                  inc("ReloadSpeed"),
	"base_projectile_speed_+%":         inc("ProjectileSpeed"),
	"number_of_additional_projectiles": flat("AdditionalProjectiles"),
	"base_chance_to_pierce_%":          flat("PierceChance"),
	"always_pierce":                    fixed("PierceChance", 100),
	"support_pierce_projectile_damage_+%_final_if_pierced_enemy": pierced,
	"support_pierce_damage_+%_final_per_pierced_target":          perPierce,
	"number_of_chains": metric("AdditionalChains"),
	"support_chain_hit_damage_+%_final_after_chaining":       when("projectileChained", more("Damage.hit")),
	"projectile_chance_to_chain_1_extra_time_from_terrain_%": metric("TerrainChainChance"),
	"projectiles_fork": fixed("ForkChance", 100),
	"support_fork_forked_projectile_damage_+%_final": when("projectileForked", more("Damage.projectile")),
	"terrain_arrow_attachment_chance_reduction_+%":   inc("TerrainArrowChance"),
	"projectiles_nova":                       metric("ProjectileNova"),
	"projectiles_rain":                       metric("ProjectileRain"),
	"skill_is_rain_skill":                    metric("RainSkill"),
	"skill_can_only_use_bow":                 flat("RequiresBow"),
	"support_fusillade_skill_speed_+%_final": more("Speed"),
	"spell_skill_%_chance_to_fire_8_additional_projectiles_in_nova":           wildshards,
	"cast_speed_additive_modifiers_also_apply_to_projectile_speed_at_%_value": flat("CastToProjectileSpeed"),
	"projectile_speed_additive_modifiers_also_apply_to_projectile_damage":     flat("ProjectileSpeedToDamage"),
	"enemies_within_x_units_avoid_your_projectiles":                           avoidNear,
	"base_number_of_additional_fissures":                                      metric("AdditionalFissures"),
	"support_additional_fissures_damage_+%_final":                             more("Damage"),
	"support_additional_fissures_skill_speed_+%_final":                        more("Speed"),
	"wall_maximum_length_+%":                                                  metric("WallLengthPct"),
	"wall_is_created_in_a_circle_instead":                                     metric("CircularWall"),
	"wall_is_created_along_a_fissure_instead":                                 metric("FissureWall"),
	"support_wall_fortress_hit_damage_+%_final":                               more("Damage.hit"),
	"blind_on_hit_vs_enemies_on_full_life":                                    when("enemyFullLife", fixed("BlindChance", 100)),
	"blind_effect_+%":                                                         together(inc("BlindEffect"), metric("SupportedBlindEffectPct")),
	"maim_on_hit_%":                                                           flat("AttackMaim"),
	"minion_elemental_resistance_%":                                           metric("SupportedMinionElementalResistance"),
	"minions_cannot_be_damaged":                                               metric("MinionImmune"),
	"minions_deal_no_damage":                                                  moreMinionImmunity,
	"remnant_pickup_range_+%":                                                 metric("RemnantPickupRangePct"),
}

func moreMinionImmunity(a supportAction, _ float64) { more("MinionDamage")(a, -100) }
func prohibit(scope string) supportOp {
	return func(a supportAction, _ float64) { more("Damage."+scope)(a, -100) }
}

func noElements(a supportAction, _ float64) {
	a.r.Stats["ElementalFocus"] = 1
	for _, key := range []string{"CannotIgnite", "CannotShock", "CannotFreeze", "CannotChill", "CannotElectrocute"} {
		flat(key)(a, 1)
	}
}
func perAilment(a supportAction, v float64) {
	more("Damage.melee")(a, elementalAilments(a)*v)
}
func attackPerAilment(a supportAction, v float64) {
	more("Damage.attack")(a, elementalAilments(a)*v)
}
func elementalAilments(a supportAction) float64 {
	n := 0
	for _, key := range []string{"enemyChilled", "enemyFrozen", "enemyShocked", "enemyIgnited", "enemyElectrocuted"} {
		if a.m.Config[key].Value == "true" {
			n++
		}
	}
	return float64(n)
}
func pierced(a supportAction, v float64) {
	if a.m.Config["piercedEnemy"].Value == "true" || a.input("piercedTargets") > 0 {
		more("Damage.projectile")(a, v)
	}
}
func perPierce(a supportAction, v float64) {
	n := a.input("piercedTargets")
	if n == 0 && a.m.Config["piercedEnemy"].Value == "true" {
		n = 1
	}
	more("Damage.projectile")(a, max(-100, n*v))
}
func avoidNear(a supportAction, v float64) {
	a.r.Stats["ProjectileExclusionMetres"] = v / 10
	if a.m.Config["enemyDistance"].Value == "" {
		missing(a.r, "enemyDistance", "Для проверки минимальной дальности снаряда задайте расстояние до цели.")
		return
	}
	if a.input("enemyDistance") < v/10 {
		if _, automatic := a.r.Stats["DefaultEnemyDistance"]; automatic {
			assumption(a.r, a.source+".distance", "Цель на базовой дистанции 2 м слишком близко для этих снарядов. Дистанцию можно изменить в условиях боя.")
		}
		prohibit("projectile")(a, 0)
	}
}
func nearAccuracy(a supportAction, v float64) {
	if a.input("enemyDistance") <= 2 {
		more("Accuracy")(a, v)
	}
}
func hourglass(a supportAction, v float64) {
	a.r.Stats["BaseCooldown"] += v / 1000
	flat("BaseCooldown")(a, v/1000)
}
func wildshards(a supportAction, v float64) {
	metric("NovaChancePct")(a, v)
	metric("ExpectedAdditionalProjectiles")(a, 8*v/100)
	assumption(a.r, a.source, "Дополнительные снаряды рассчитаны в среднем на применение. В одну цель засчитывается один снаряд.")
}

func supportPart(id string) (clientmeta.Part, bool) {
	chains := clientmeta.Actions(id)
	if len(chains) != 1 || chains[0].Unused || !supportedLink(chains[0]) {
		return clientmeta.Part{}, false
	}
	root := chains[0].Root
	if root.Kind != "support" || len(root.Parts) != 1 {
		return clientmeta.Part{}, false
	}
	p := root.Parts[0]
	return p, len(p.Stats)+len(p.Flags)+len(p.Values) > 0 && len(p.Base) == 0
}

func actionKeys(p clientmeta.Part) []string {
	all := maps.Clone(p.Stats)
	if all == nil {
		all = map[string]float64{}
	}
	for _, stats := range p.Values {
		maps.Copy(all, stats)
	}
	keys := slices.Sorted(maps.Keys(all))
	return append(keys, p.Flags...)
}

func mappedSupport(id string) bool {
	p, ok := supportPart(id)
	if !ok {
		return false
	}
	for _, k := range actionKeys(p) {
		if supportActions[k] == nil && !levelParam(k) {
			return false
		}
	}
	return true
}

func (a supportAction) valueLevel(p clientmeta.Part, rank int) int {
	// Эти шкалы GGG состоят из трёх рангов самой поддержки.
	switch p.ID {
	case "SupportChanceToFreezePlayer", "SupportSpreadingFrostPlayer":
		return rank
	}
	if level := int(a.r.Stats["EffectiveGemLevel"]); level > 0 {
		return level
	}
	return primaryGem(a.m).Level
}

func (a supportAction) apply(id string, rank int) bool {
	p, ok := supportPart(id)
	if !ok || !mappedSupport(id) {
		return false
	}
	if p.ID == overchannelAction {
		a.r.Stats["OverchannelWindowMS"] = clientmeta.Actions(id)[0].Linked[0].Parts[0].Stats[overchannelDuration]
		assumption(a.r, a.source, "Последовательные применения без пауз считаются непрерывным поддержанием. Усиление получает первое следующее умение без поддержания, применённое вручную.")
	}
	if p.ID == hardyTotems {
		a.hardyBlast(clientmeta.Actions(id)[0].Linked[0].Parts[0])
	}
	if p.ID == "SupportQuillburstPlayer" {
		a.quill(clientmeta.Actions(id)[0].Linked[0])
	}
	if len(p.Values) > 0 {
		level := a.valueLevel(p, rank)
		if len(p.Values[level]) == 0 {
			return false
		}
		stats := make(map[string]float64)
		maps.Copy(stats, p.Stats)
		maps.Copy(stats, p.Values[level])
		p.Stats = stats
		p.Values = nil
	}
	a.applyStats(p)
	switch p.ID {
	case "SupportScatteredFragmentsPlayer":
		assumption(a.r, a.source, "Разброс фрагментов меняет дальность и скорость. Число попаданий по цели зависит от траектории.")
	case "SupportToxicResiduePlayer":
		assumption(a.r, a.source, "Для отравления снарядом включите прохождение через активное облако в условиях боя. Учитываются прямые попадания героя во время действия облака.")
	}
	return true
}

func (a supportAction) applyStats(p clientmeta.Part) {
	for _, k := range actionKeys(p) {
		op := parameterOperation(p, k)
		if op == nil {
			continue
		}
		v, found := p.Stats[k]
		if !found {
			v = 1
		}
		op(a, v)
	}
}

func parameterOperation(p clientmeta.Part, k string) supportOp {
	if k == "skill_unusable_until_moved_X_distance" && p.Stats["base_warcry_echo_X_times"] > 0 {
		return flat("CryDistance")
	}
	if k == "support_jagged_ground_base_duration_ms" && p.Has("aftershocks_create_jagged_ground") {
		return flat("JaggedAftershockMS")
	}
	return supportActions[k]
}
