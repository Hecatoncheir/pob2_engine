package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"math"
)

// Модификаторы с простым условием проверяются в выбранном состоянии боя.
// События с изменяемым состоянием (разрушение брони, расход магазина)
// обрабатываются непосредственно при попадании.
var impactOps = map[string]supportOp{
	"non_skill_base_fire_damage_%_to_gain_as_chaos":                                              flat("FireAsExtraChaos"),
	"non_skill_base_cold_damage_%_to_gain_as_chaos":                                              flat("ColdAsExtraChaos"),
	"non_skill_base_lightning_damage_%_to_gain_as_chaos":                                         flat("LightningAsExtraChaos"),
	"non_skill_base_physical_damage_%_to_gain_as_chaos":                                          flat("PhysicalAsExtraChaos"),
	"base_chaos_damage_can_ignite":                                                               flat("ChaosIgnite"),
	"chaos_damage_can_shock":                                                                     flat("ChaosShock"),
	"chaos_damage_can_freeze":                                                                    flat("ChaosFreeze"),
	"chaos_damage_%_dealt_as_armour_break":                                                       flat("ChaosBreak"),
	"lightning_damage_roll_always_min_or_max":                                                    together(flat("ExtremeLightning"), metric("LightningExtremeRolls")),
	"support_deadly_heralds_damage_+%_final":                                                     more("Damage"),
	"support_bloodlust_melee_physical_damage_+%_final_vs_bleeding_enemies":                       when("enemyBleeding", more("Damage.meleePhysical")),
	"apply_X_incision_on_hit":                                                                    flat("IncisionOnHit"),
	"support_incision_bleeding_effect_+%_final_per_incision_consumed_recently_up_to_30%":         incisionBonus,
	"support_auto_shotgun_attack_speed_+%_final":                                                 together(more("Speed.attack"), flat("ShotSpeedOnly")),
	"support_auto_shotgun_damage_+%_final":                                                       more("Damage"),
	"support_auto_shotgun_projectile_count_+%_final":                                             more("BoltProjectiles"),
	"support_auto_shotgun_reload_speed_+%_final":                                                 more("ReloadSpeed"),
	"support_double_barrel_number_of_crossbow_bolts_+":                                           flat("ExtraBolts"),
	"extract_up_to_X_additional_impale_stacks_on_hit":                                            together(flat("ExtraImpalesExtracted"), metric("ExtraImpalesPerHit")),
	"support_upheaval_area_of_effect_+%_final":                                                   more("SkillArea"),
	"support_chaotic_assassination_damage_over_time_+%_final_against_full_life_enemies":          when("enemyFullLife", more("Damage.dot")),
	"support_chaotic_assassination_skill_effect_duration_+%_final":                               more("SkillDuration"),
	"support_swift_affliction_non_ailment_damage_over_time_+%_final_if_duration_below_1_second":  flat("ShortDot"),
	"support_swift_affliction_skill_effect_and_damaging_ailment_duration_+%_final":               together(more("DamagingDuration"), more("SkillDuration")),
	"support_drained_ailment_damage_over_time_+%_final_if_ailment_consumed":                      when("consumedAilment", more("Damage.dot")),
	"support_acrimony_damage_over_time_+%_final":                                                 more("Damage.dot"),
	"skill_enemies_affected_by_non_ailment_damage_over_time_life_regeneration_rate_+%":           inc("EnemyLifeRegeneration"),
	"support_djinn_lineage_damage_+%_final_per_different_command_in_last_8_seconds":              perCounter("matchingCommands", more("Damage")),
	"support_infusion_inhibitor_damage_+%_final_if_you_have_infusion":                            when("hasFireInfusion hasColdInfusion hasLightningInfusion", more("Damage")),
	"support_fire_inhibitor_cold_and_lightning_damage_+%_final_if_you_have_a_fire_infusion":      when("hasFireInfusion", together(more("Damage.cold"), more("Damage.lightning"))),
	"support_cold_inhibitor_fire_and_lightning_damage_+%_final_if_you_have_a_cold_infusion":      when("hasColdInfusion", together(more("Damage.fire"), more("Damage.lightning"))),
	"support_lightning_inhibitor_fire_and_cold_damage_+%_final_if_you_have_a_lightning_infusion": when("hasLightningInfusion", together(more("Damage.fire"), more("Damage.cold"))),
	"cannot_consume_infusions":                                                                   together(flat("KeepInfusion"), metric("InfusionConsumptionBlocked")),
	"cannot_consume_cold_infusions":                                                              together(flat("KeepColdInfusion"), metric("ColdInfusionConsumptionBlocked")),
	"cannot_consume_fire_infusions":                                                              together(flat("KeepFireInfusion"), metric("FireInfusionConsumptionBlocked")),
	"cannot_consume_lightning_infusions":                                                         together(flat("KeepLightningInfusion"), metric("LightningInfusionConsumptionBlocked")),
	"support_minion_pact_damage_+%_final":                                                        flat("PactMore"),
	"support_minion_pact_user_life_%_removed_from_nearby_minion":                                 flat("PactCostPct"),
	"skill_consume_corpse_within_X_units_on_use":                                                 metres("CorpseRadiusMetres"),
	"skill_consume_up_to_X_corpses_on_use":                                                       flat("CorpseLimit"),
	"support_chaos_damage_+%_final_if_corpse_consumed_on_use":                                    flat("CorpseMore"),
	"support_chaos_damage_+%_final_per_corpse_consumed_on_use":                                   flat("CorpseMoreEach"),
	"support_crystalshatter_buff_duration":                                                       flat("CrystalMS"),
	"support_crystalshatter_buff_damage_%_gained_as_extra_cold_per_2000_crystal_life":            flat("CrystalCold"),
	"base_bleed_duration_+%":                                                                     inc("BleedDuration"),
	"bleeding_monsters_attack_speed_+%":                                                          when("enemyBleeding", inc("EnemyAttackSpeed")),
	"bleeding_monsters_movement_velocity_+%":                                                     when("enemyBleeding", inc("EnemyMovementSpeed")),
	"apply_X_stacks_of_critical_weakness_on_hit_vs_enemies_on_full_life":                         when("enemyFullLife", flat("OpeningWeakness")),
	"support_overextend_critical_strike_multiplier_+%_final":                                     more("CritBonus"),
	"daze_self_on_critical_hit_for_X_ms":                                                         flat("SelfDazeMS"),
	"support_lockdown_distance_based_pin_damage_+%_final":                                        lockdown,
}

func incisionBonus(a supportAction, v float64) {
	pct := min(30, v*math.Floor(max(0, a.input("incisionsConsumed"))))
	more("BleedMagnitude")(a, pct)
	a.r.Stats["IncisionBleedMorePct"] = pct
}
func lockdown(a supportAction, v float64) {
	// До предела ближней дистанции. Дальше используется линейная оценка.
	distance := max(0, a.input("enemyDistance"))
	bonus := v * max(0, 1-distance/3.5)
	more("PinBuildup")(a, bonus)
	a.r.Stats["PinProximityMorePct"] = bonus
	assumption(a.r, a.source, "Бонус к накоплению обездвиживания оценён линейно до 3,5 м. Укажите расстояние до противника.")
}

func impactConditions(m build.Model, r *calculation.Result) {
	a := supportAction{m, r, "support.conditions"}
	b := func(name string) float64 { return r.Modifiers.Resolve(name, nil).Base }
	s := r.Stats
	if limit := b("CorpseLimit"); limit > 0 {
		n := math.Floor(min(limit, max(0, a.input("nearbyCorpses"))))
		s["CorpsesPerUse"] = n
		if n > 0 {
			more("Damage.chaos")(a, b("CorpseMore")+n*b("CorpseMoreEach"))
		}
		assumption(r, a.source, "Число доступных трупов в радиусе поглощения задаётся перед каждым применением. При отсутствии трупов усиления нет.")
	}
	if ms := b("CrystalMS"); ms > 0 {
		life := max(0, a.input("recentIceCrystalLife"))
		seconds := max(0, ms/1000-a.input("crystalAgeSeconds"))
		s["CrystalBuffRemaining"] = seconds
		if seconds > 0 && life > 0 {
			flat("GainCold")(a, math.Floor(life/2000)*b("CrystalCold"))
		}
		assumption(r, a.source, "Бонус кристаллов рассчитан для указанного запаса здоровья и времени с момента разрушения.")
	}
	if v := r.Modifiers.Resolve("EnemyAttackSpeed", nil); v.Known {
		s["BleedingEnemyAttackSpeedPct"] = v.Apply(100, modifier.Exact)
		s["BleedingEnemyMovementSpeedPct"] = r.Modifiers.Resolve("EnemyMovementSpeed", nil).Apply(100, modifier.Exact)
	}
	projectileConditions(a, b)
	battlefieldConditions(a, b)
}
func pact(a supportAction, pct, damage float64) {
	required := math.Floor(a.r.Stats["Life"] * pct / 100)
	a.r.Stats["MinionPactRequiredLife"] = required
	if required > 0 && a.input("boundMinionLife") >= required {
		a.r.Stats["MinionPactLifePerUse"] = required
		more("Damage")(a, damage)
	}
	assumption(a.r, a.source, "Для договора проверяется здоровье одного ближайшего приспешника перед каждым применением. Восстановление его здоровья между ударами не предполагается автоматически.")
}
