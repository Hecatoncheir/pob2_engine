package clientmeta

// Только однозначные свойства одного действия. Если GGG добавит условие,
// сохраняем диагностику всего камня до проверки нового набора свойств.
var directEffects = map[string]string{
	"gain_x_rage_on_melee_hit":                                  "rageStrike",
	"support_rage_attack_damage_+%_final":                       "attackDamage",
	"support_rage_attack_speed_+%_while_not_at_maximum_rage":    "rageAttackSpeed",
	"base_bleed_duration_+%":                                    "bleedDurationInc",
	"support_physical_damage_taken_while_bleeding_+%":           "openWound",
	"support_spell_echo_number_of_echo_cascades":                "echoes",
	"support_multicast_cast_speed_+%_final":                     "castMore",
	"echoed_spell_area_of_effect_+%":                            "echoArea",
	"support_precision_accuracy_rating_+%":                      "accuracyInc",
	"support_overpower_hit_damage_stun_multiplier_+%_final":     "stunMore",
	"support_overpower_damage_+%_final":                         "damage",
	"support_double_barrel_number_of_crossbow_bolts_+":          "bonusBolts",
	"support_double_barrel_crossbow_reload_speed_-%_final":      "slowerReload",
	"crossbow_attack_%_chance_to_not_consume_ammo":              "saveAmmo",
	"support_ammo_conservation_crossbow_reload_speed_+%_final":  "reloadMore",
	"support_deceleration_projectile_damage_+%_final":           "projectileMore",
	"support_slower_projectiles_projectile_speed_+%_final":      "projectileSpeedMore",
	"number_of_additional_projectiles":                          "extraProjectiles",
	"support_nova_projectiles_damage_+%_final":                  "damage",
	"support_spiral_projectiles_damage_+%_final":                "damage",
	"support_fusillade_skill_speed_+%_final":                    "actionSpeedMore",
	"support_multiple_damage_+%_final":                          "damage",
	"support_scattershot_skill_speed_+%_final":                  "actionSpeedMore",
	"terrain_arrow_attachment_chance_reduction_+%":              "terrainArrowChance",
	"support_heft_maximum_physical_damage_+%_final":             "maxPhysical",
	"base_projectile_speed_+%":                                  "projectileVelocity",
	"support_hypothermia_hit_damage_freeze_multiplier_+%_final": "freezeGain",
	"freeze_duration_+%":                                        "freezeTime",
	"base_skill_area_of_effect_+%":                              "area",
	"support_concentrated_effect_skill_area_of_effect_+%_final": "areaMore",
	"support_area_concentrate_area_damage_+%_final":             "areaDamage",
	"minion_command_skill_cooldown_speed_+%":                    "commandRecovery",
	"support_command_skill_damage_+%_final":                     "commandDamage",
}

func staticEffects(chains []Chain) map[string]float64 {
	if len(chains) != 1 || len(chains[0].Linked) != 0 || len(chains[0].Root.Parts) != 1 {
		return nil
	}
	p := chains[0].Root.Parts[0]
	if len(p.Flags) != 0 || len(p.Base) != 0 || len(p.Values) != 0 || len(p.Stats) == 0 || len(p.Damage) != 0 {
		return nil
	}
	effects := map[string]float64{}
	for key, v := range p.Stats {
		alias := directEffects[key]
		if alias == "" {
			return nil
		}
		effects[alias] = v
	}
	return effects
}

func loadDirectEffects() {
	for id, rule := range data.Supports {
		if len(rule.Effects) > 0 {
			continue
		}
		if effects := staticEffects(graph[id]); effects != nil {
			rule.Effects = effects
			data.Supports[id] = rule
		}
	}
}
