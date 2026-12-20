package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

var qualityByAction = map[string]struct{ stat, kind, metric string }{
	"shock_effect_+%":                                           {"ShockMagnitude", modifier.Increase, "QualityShockMagnitude"},
	"impale_magnitude_+%":                                       {"ImpaleMagnitude", modifier.Increase, "QualityImpaleMagnitude"},
	"base_chance_to_not_consume_corpse_%":                       {"PreserveCorpse", modifier.Base, "QualityCorpsePreserveChance"},
	"active_skill_physical_damage_+%_final":                     {"Damage.physical", modifier.More, "QualityPhysicalMore"},
	"active_skill_cold_damage_+%_final":                         {"Damage.cold", modifier.More, "QualityColdMore"},
	"active_skill_lightning_damage_+%_final":                    {"Damage.lightning", modifier.More, "QualityLightningMore"},
	"active_skill_damage_+%_final":                              {"Damage", modifier.More, "QualityDamageMore"},
	"active_skill_hit_damage_stun_multiplier_+%_final":          {"StunBuildup", modifier.More, "QualityStunMore"},
	"active_skill_bleeding_effect_+%_final":                     {"BleedMagnitude", modifier.More, "QualityBleedMore"},
	"attack_speed_+%":                                           {"Speed.attack", modifier.Increase, "QualityAttackSpeed"},
	"spell_skills_fire_2_additional_projectiles_final_chance_%": {"SpellProjectilePairChance", modifier.Base, "QualityExtraPairChance"},
	"active_skill_ignite_chance_+%_final":                       {"IgniteChance", modifier.More, "QualityIgniteChanceMore"},
	"shade_duration_+%":                                         {"ShadeDuration", modifier.Increase, "QualityShadeDuration"},
	"active_skill_cast_speed_+%_final":                          {"Speed.spell", modifier.More, "QualityCastSpeedMore"},
	"base_cast_speed_+%":                                        {"Speed.spell", modifier.Increase, "QualityCastSpeed"},
	"base_cooldown_speed_+%":                                    {"CooldownRecovery", modifier.Increase, "QualityCooldownRecovery"},
	"active_skill_ignite_duration_+%_final":                     {"IgniteDuration", modifier.More, "QualityIgniteDuration"},
	"active_skill_area_of_effect_+%_final":                      {"SkillArea", modifier.More, "QualityAreaMore"},
	"base_projectile_speed_+%":                                  {"ProjectileSpeed", modifier.Increase, "QualityProjectileSpeed"},
}

// Эти эффекты относятся к отдельному событию, а не ко всем ударам группы.
var eventQuality = map[string]string{
	"active_skill_damage_+%_final_vs_fully_broken_armour":           "QualityAgainstBroken",
	"enemy_additional_critical_strike_multiplier_against_self":      "QualityMarkBonus",
	"broken_stance_hit_limit":                                       "QualityStanceHits",
	"empower_barrage_damage_-%_final_with_repeated_projectiles":     "QualityRepeatPenalty",
	"lightning_rod_%_chance_for_additional_burst_on_landing":        "RodExtraBurstChance",
	"lightning_strike_damage_+%_final_per_power_charge":             "ThunderMorePerCharge",
	"earthshatter_damage_+%_final_per_spike":                        "SpikeMorePerSpike",
	"active_skill_stun_threshold_+%_while_performing_action":        "ActionStunThresholdPct",
	"active_skill_damage_+%_final_vs_chilled_enemies":               "MoreAgainstChilled",
	"active_skill_all_elemental_exposure_compounding_magnitude_cap": "BombExtraCap",
	"base_spell_%_chance_to_echo":                                   "EchoChance",
}

// Для простых прибавок берём масштаб качества непосредственно из действия
// GGG. Радиус выводится в единицах клиента без подмены его площади.
func qualityFromAction(r *calculation.Result, g build.Gem, source string) bool {
	if g.ID == frostflameID || g.ID == chargedflameID {
		return true
	}
	if g.ID == corpseCloudID || g.ID == plungeGem || g.ID == pounceGem || conductiveSkill(g.ID) {
		return true
	}
	if specialQuality(r, g, source) {
		return true
	}
	if bladeQuality(r, g) {
		return true
	}
	chains := clientmeta.Actions(g.ID)
	if len(chains) != 1 {
		return false
	}
	if spiritQualityKnown(chains[0]) || effectQuality(r, g, chains[0], source) {
		return true
	}
	if len(chains[0].Root.Quality) != 1 {
		return false
	}
	return rootQuality(r, g, source, chains[0].Root)
}

// Эти прибавки читаются при подготовке действия или события ротации.
var rotationQuality = map[string]string{
	"ArcticArmourPlayer":   "maximum_number_of_arctic_armour_stationary_stacks",
	"ShieldChargePlayer":   "base_additional_damage_from_distance_+%_final",
	"EnervatingNovaPlayer": "active_skill_electrocutes_as_though_dealt_damage_+%_final",
	sandDiskAction:         sandDiskDuration,
	verisiumAction:         verisiumDuration,
	snowAction:             "tempest_of_the_mutewind_projectile_added_cold_damage_%_of_weapon_damage",
	forgeAction:            "redblade_forge_maximum_durability",
	seaAction:              "brinerot_conduit_maximum_durability",
	whispersAction:         "dark_whispers_cry_gain_all_damage_%_as_chaos",
}

func rootQuality(r *calculation.Result, g build.Gem, source string, a clientmeta.Action) bool {
	if key, ok := rotationQuality[a.ID]; ok {
		return a.Quality[key] != 0
	}
	if g.ID == blazingVortexID {
		return a.Quality["base_number_of_tornado_shots_allowed"] != 0
	}
	if g.ID == tornadoShotID {
		return a.Quality["tornado_shot_projectile_damage_+%_final"] != 0
	}
	switch a.ID {
	case arenaBlood, valakosChargeAction, galvanicFieldAction:
		return true
	case arsonistSummon:
		if g.Quality > 0 {
			warn(r, source, "Качество добавлено к урону взрыва. Дополнительные снаряды обычной атаки ещё не рассчитаны.")
		}
		return true
	}
	if weaponQuality(a.ID) || spellEffectQuality(a.ID) || petQuality(a.ID) {
		return true
	}
	for key := range a.Quality {
		return otherQuality(r, g, source, a, key)
	}
	return false
}

func weaponQuality(id string) bool {
	switch id {
	case sandScourAction, detonateMinionAction, hollowFocusAction, oilBarrageAction, flameBreathAction, cracklingPalmAction, bladeVortexAction:
		return true
	case starbornOnslaught:
		return true
	case grimAction, eclipseAction, refutationAction, mantraAction, triskelionAction, selfSacrificeAction, stormLance, volcanicFissure, shockChain, windSerpent, emergencyReload, pinnacleAction:
		return true
	case cycloneAction, arcticCyclone, hollowResonance, "DetonatingArrowPlayer", "PoisonBurstArrowPlayer", "TempestBellPlayer", "SnipePlayer", "GatheringStormPlayer", "PerfectStrikePlayer":
		return true
	case "ExplosiveConcoctionPlayer", "ShatteringConcoctionPlayer", "FulminatingConcoctionPlayer", "EarthquakePlayer", "StormcallerArrowPlayer", "FangsOfFrostPlayer", "DisengagePlayer", "EscapeShotPlayer", "LightningSpearPlayer":
		return true
	case "FlickerStrikePlayer", "SpiralVolleyPlayer", "KillingPalmPlayer", "CullTheWeakPlayer", "StormWavePlayer", "GaleStrikePlayer", "WhirlingAssaultPlayer", "TempestFlurryPlayer", "RakePlayer", "SeismicCryPlayer":
		return true
	}
	return clientmeta.FormAttack(id)
}

func otherQuality(r *calculation.Result, g build.Gem, source string, a clientmeta.Action, key string) bool {
	value := a.QualityBonus(g.Quality, key)
	if a.ID == "RagingSpiritsPlayer" && key == "base_number_of_raging_spirits_allowed" {
		return true
	}
	if a.ID == "EvisceratePlayer" && key == "eviscerate_number_of_flickers_per_frenzy_charges_consumed" {
		return true
	}
	if a.ID == superchargedSlamAction && key == superchargedSlamStageQuality {
		return true
	}
	if a.ID == rainSteelAction && key == "base_number_of_projectiles" {
		r.Modifiers.Add("AdditionalProjectiles", modifier.Base, value, source+".quality")
		return true
	}
	if metric := eventQuality[key]; metric != "" {
		r.Stats[metric] = value
		if metric == "EchoChance" {
			assumption(r, source+".quality", "Шанс эха накапливается между ручными сотворениями. Повтор занимает время и не оплачивается второй раз.")
		}
		return true
	}
	effect, ok := qualityByAction[key]
	if !ok {
		return false
	}
	r.Stats[effect.metric] = value
	r.Modifiers.Add(effect.stat, effect.kind, value, source+".quality")
	return true
}

func spellFlag(id string, variant int, flag string) bool {
	chains := clientmeta.Actions(id)
	if len(chains) != 1 {
		return false
	}
	parts := chains[0].Root.Parts
	index := max(variant, 1) - 1
	return index < len(parts) && parts[index].Has(flag)
}

func bladeQuality(r *calculation.Result, g build.Gem) bool {
	choices := clientmeta.Attacks(g.ID)
	if len(choices) == 0 || choices[0].Weapon != "dagger" {
		return false
	}
	q := clientmeta.Actions(g.ID)[0].Root.Quality
	for key, metric := range map[string]string{"active_skill_poison_effect_+%_final": "QualityPoison", "active_skill_base_all_damage_%_to_gain_as_chaos": "QualityGainChaos"} {
		if v := q[key]; v != 0 {
			r.Stats[metric] = float64(g.Quality) * v / 1000
			return true
		}
	}
	return false
}

func specialQuality(r *calculation.Result, g build.Gem, source string) bool {
	if g.ID == darkEffigy || g.ID == flameEffigy {
		return true
	}
	if _, ok := heraldHit(g.ID); ok {
		return true
	}
	if g.ID == "Metadata/Items/Gems/SkillGemBloodiedBlade" {
		bonus := clientmeta.Actions(g.ID)[0].Root.QualityBonus(g.Quality, "active_skill_bleeding_effect_+%_final")
		r.Modifiers.Add("BleedMagnitude", modifier.More, bonus, source+".quality")
		return true
	}
	if g.ID == "Metadata/Items/Gems/SkillGemPerforate" {
		// Бонус действует только на первый завершающий удар из стойки.
		r.Stats["ReadiedPhysicalGainPct"] = clientmeta.Actions(g.ID)[0].Root.QualityBonus(g.Quality, readiedGain)
		return true
	}

	return false
}
