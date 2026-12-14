package clientmeta

// Только однозначные свойства одного действия. Если GGG добавит условие,
// сохраняем диагностику всего камня до проверки нового набора свойств.
var directEffects = map[string]string{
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
	if len(p.Flags) != 0 || len(p.Values) != 0 || len(p.Stats) == 0 || len(p.Damage) != 0 {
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
