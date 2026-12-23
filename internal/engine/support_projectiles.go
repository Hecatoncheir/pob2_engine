package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"math"
)

func metres(key string) supportOp {
	return func(a supportAction, v float64) { a.r.Stats[key] = v / 10 }
}

var projectileOps = map[string]supportOp{
	"skill_fragment_max_firing_distance_override":                     metres("FragmentMaxDistanceMetres"),
	"skill_fragment_min_firing_distance_override":                     metres("FragmentMinDistanceMetres"),
	"skill_fragments_use_normal_distribution":                         metric("FragmentNormalDistribution"),
	"support_scattered_fragments_projectile_speed_+%_final":           together(more("ProjectileSpeed"), metric("FragmentSpeedMorePct")),
	"support_scattered_fragments_projectile_speed_+%_variation_final": metric("FragmentSpeedVariationPct"),
	"support_poison_gas_clouds_applies_residue_to_projectile":         metric("ToxicResidue"),
	"support_toxic_residue_poison_effect_+%_final":                    metric("ToxicResiduePoisonMorePct"),

	"modifiers_to_number_of_projectiles_instead_apply_to_terrain_only_chains": flat("TerrainInstead"),
	"skill_has_spectral_arrows":                                             flat("SpectralShot"),
	"support_spectral_arrows_base_duration_ms":                              flat("SpectralWaitMS"),
	"support_spectral_arrows_delay_between_projectiles_ms":                  flat("SpectralIntervalMS"),
	"support_spectral_arrows_maximum_spectral_arrows":                       flat("SpectralLimit"),
	"support_spectral_arrows_damage_+%_final_with_non_spectral_projectiles": flat("OrdinaryDamagePct"),
	"support_spectral_arrows_damage_+%_final_with_spectral_projectiles":     flat("SpectralDamagePct"),
	"support_multiple_arrows_projectile_speed_+%_final":                     more("ProjectileSpeed"),
	"support_scattershot_skill_speed_+%_final":                              more("Speed"),
	"support_nova_projectiles_damage_+%_final":                              more("Damage.projectile"),
	"support_dominus_grasp_chain_count_+%_final":                            more("ChainCount"),
	"always_chain_from_shocked_enemies":                                     when("enemyShocked", flat("InitialChain")),
	"flamepierce_pierce_one_ignited_enemy":                                  when("enemyIgnited", fixed("PierceChance", 100)),
	"freezefork_fork_once_on_hitting_frozen_enemy":                          when("enemyFrozen", metric("InitialForks")),
	"flamepierce_maximum_added_fire_damage_if_pierced_ignited_enemy":        when("piercedIgnited", flat("DamageMax.fire")),
	"flamepierce_minimum_added_fire_damage_if_pierced_ignited_enemy":        when("piercedIgnited", flat("DamageMin.fire")),
	"freezefork_maximum_added_cold_damage_if_forked_from_frozen_enemy":      when("forkedFrozen", flat("DamageMax.cold")),
	"freezefork_minimum_added_cold_damage_if_forked_from_frozen_enemy":      when("forkedFrozen", flat("DamageMin.cold")),
	"generic_knockback_distance_limit":                                      metres("KnockbackLimitMetres"),
	"support_arms_length_knockback_distance_+%_final":                       more("KnockbackDistance"),
	"global_knockback": flat("AlwaysKnockback"),
	"apply_attack_projectile_weakness_%_on_knockback":                                   when("enemyKnockedBack", flat("KnockbackWeakness")),
	"called_shot_aiming_delay_ms":                                                       flat("AimDelayMS"),
	"called_shot_angle_allowance_degs":                                                  flat("AimDegrees"),
	"support_called_shots_projectile_damage_+%_final_when_matching_direction":           flat("AlignedDamage"),
	"support_called_shots_additional_projectiles_when_matching_indicated_direction":     flat("AlignedProjectiles"),
	"support_called_shots_enable_directional_buff":                                      flat("Alignment"),
	"support_static_charge_%_damage_gained_as_lightning_per_10_charge":                  flat("VoltDamage"),
	"support_static_charge_X_chains_per_40_charge":                                      flat("VoltChains"),
	"support_static_charge_charge_gain_per_metre":                                       flat("VoltPerMetre"),
	"support_static_charge_maximum_charge":                                              flat("VoltCap"),
	"gain_X_wildshard_stacks_on_cast":                                                   flat("WildshardGain"),
	"spell_skill_%_chance_to_fire_8_additional_projectiles_in_nova_per_wildshard_stack": flat("NovaPerWildshard"),
	"nova_skills_cast_at_target_location":                                               metric("NovaCentredOnTarget"),
	"throw_trap_target_distance_override":                                               metres("TrapThrowDistanceMetres"),
	"trap_detonation_radius_+%":                                                         inc("TrapTriggerRadius"),
	"traps_have_legs":                                                                   metric("MovingTraps"),
}

// Важен уже пройденный путь. Повторный удар тем же снарядом
// не добавляется к урону одиночной цели при разделении или переходе.
func projectileConditions(a supportAction, b func(string) float64) {
	s := a.r.Stats
	if b("InitialChain") > 0 || a.r.Modifiers.Resolve("ChainCount", nil).Known {
		n := max(0, a.input("baseChains")+s["AdditionalChains"])
		s["ExpectedChains"] = max(b("InitialChain"), a.r.Modifiers.Resolve("ChainCount", nil).Apply(n, modifier.Exact))
	}
	if b("AimDelayMS") > 0 {
		alignShot(a, b)
	}
	if b("VoltCap") > 0 {
		charge := min(b("VoltCap"), math.Floor(max(0, a.input("actionTravel"))*b("VoltPerMetre")))
		s["VoltCharges"] = charge
		flat("GainLightning")(a, math.Floor(charge/10)*b("VoltDamage"))
		s["AdditionalChains"] += math.Floor(charge/40) * b("VoltChains")
		assumption(a.r, a.source, "Заряд выстрела оценён по пройденным метрам перед каждым применением.")
	}
	if b("WildshardGain") > 0 {
		chance := novaFrequency(b("WildshardGain") * b("NovaPerWildshard") / 100)
		s["NovaChancePct"] = 100 * chance
		s["ExpectedAdditionalProjectiles"] += 8 * chance
		assumption(a.r, a.source, "Среднее за полный цикл накопления осколков со сбросом при срабатывании. По одной цели засчитан один снаряд.")
	}
	if v := a.r.Modifiers.Resolve("KnockbackDistance", nil); v.Known {
		s["KnockbackDistanceMultiplier"] = v.Apply(1, modifier.Exact)
		distance := v.Apply(a.input("baseKnockbackMetres"), modifier.Exact)
		if limit := s["KnockbackLimitMetres"]; limit > 0 {
			distance = min(distance, limit)
		}
		s["KnockbackMetres"] = distance
		if b("AlwaysKnockback") > 0 {
			s["KnockbackChance"] = 100
		}
	}
	if v := a.r.Modifiers.Resolve("TrapTriggerRadius", nil); v.Known {
		s["TrapTriggerRadiusMultiplier"] = v.Apply(1, modifier.Exact)
	}
}

// Перенос выполняется после всех поддержек. Базовое число снарядов
// и штрафы урона от других камней остаются у исходного умения.
func transferProjectiles(a supportAction) {
	if a.r.Modifiers.Resolve("TerrainInstead", nil).Base == 0 {
		return
	}
	n := a.r.Modifiers.Resolve("AdditionalProjectiles", nil).Base
	if n != 0 {
		flat("AdditionalProjectiles")(a, -n)
		flat("TerrainOnlyChains")(a, n)
	}
	s := a.r.Stats
	s["ExpectedTerrainChains"] = max(0, n+s["ExpectedAdditionalProjectiles"])
	s["ExpectedAdditionalProjectiles"] = 0
	s["ExpectedProjectiles"] = configured(a.m, "baseProjectileCount", 1)
	s["PierceChance"] = 100
	assumption(a.r, a.source+".ricochet", "Дополнительные снаряды переходят в отскоки от препятствий. Повторное попадание в ту же цель от отскока не предполагается.")
}

func (c clientScenario) terrainChains() {
	if !c.has("TerrainInstead") {
		return
	}
	s := c.s
	base := configured(c.m, "baseProjectileCount", 1)
	extra := max(0, s["ExpectedProjectiles"]-base)
	if c.flags["spellSkill"] {
		extra += 2 * c.chance("SpellProjectilePairChance")
		s["ExpectedExtraSpellProjectiles"] = 0
	}
	s["ExpectedTerrainChains"] += extra
	s["ExpectedProjectiles"] = base
	if c.flags["fragmentSkill"] {
		s["ExpectedFragmentProjectiles"] = base
	}
}

func alignShot(a supportAction, b func(string) float64) {
	s := a.r.Stats
	s["AimDelaySeconds"] = b("AimDelayMS") / 1000
	s["AimAllowanceDegrees"] = b("AimDegrees")
	if a.m.Config["shotAngle"].Value == "" || a.input("aimSeconds") < s["AimDelaySeconds"] {
		assumption(a.r, a.source, "Для усиления выстрела задайте время прицеливания и отклонение от текущего указателя. Положение указателя меняется после попадания по направлению.")
		return
	}
	angle := math.Abs(math.Remainder(a.input("shotAngle"), 360))
	if angle <= b("AimDegrees") && b("Alignment") > 0 {
		s["MatchedDirection"] = 1
		more("Damage.projectile")(a, b("AlignedDamage"))
		flat("AdditionalProjectiles")(a, b("AlignedProjectiles"))
	}
}

// Сумма вероятностей дойти до каждого броска даёт среднее число
// применений до первого успеха. После успеха серия начинается заново.
func novaFrequency(step float64) float64 {
	if step <= 0 {
		return 0
	}
	attempts, survival := 0., 1.
	for n := 1.; survival > 1e-12 && n <= 10000; n++ {
		attempts += survival
		survival *= max(0, 1-step*n)
	}
	return 1 / attempts
}
