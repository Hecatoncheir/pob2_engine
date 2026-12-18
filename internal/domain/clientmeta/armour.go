package clientmeta

// Цепочки действий уже содержат шкалы попаданий, свойства качества
// и величины разрушения. Привязываем только проверенные идентификаторы.
func loadArmourActions() {
	for gem, chains := range graph {
		if len(chains) != 1 {
			continue
		}
		action := chains[0].Root
		if len(action.Parts) == 0 {
			continue
		}
		part := action.Parts[0]
		switch part.ID {
		case "ArmourBreakerPlayer":
			registerMace(gem, action, "Разрушитель брони", "armour_breaker_armour_break_amount_+%_final", "armourBreak")
		case "SunderPlayer":
			registerMace(gem, action, "Раскол", "accuracy_range_penalty_+%", "rangePenalty")
		case "SupportArmourDemolisherPlayer", "SupportArmourDemolisherPlayerTwo":
			registerArmourSupport(gem, part, "ArmourDemolisher", "breakMore", "support_increased_armour_break_armour_break_amount_+%_final")
		case "SupportEnduranceChargeOnArmourBreak", "SupportArmourBreakPlayer", "SupportArmourBreakPlayerTwo", "SupportArmourBreakPlayerThree":
			registerArmourSupport(gem, part, "EnduranceOnBreak", "breakCharge", "surpassing_chance_%_to_gain_endurance_charge_per_monster_power_on_full_armour_break")
		case "SupportExploitWeaknessPlayer":
			registerArmourSupport(gem, part, "ExploitWeakness", "consumeBreak", "support_gem_consume_enemy_fully_broken_armour_to_gain_damage_+%_final")
		}
	}
}

func registerMace(gem string, action Action, label, quality, key string) {
	part := action.Parts[0]
	if len(part.Damage) != 40 || action.Quality[quality] == 0 {
		panic("Неполная шкала атаки " + part.ID)
	}
	damage := make(map[int]int, len(part.Damage))
	for level, pct := range part.Damage {
		damage[level] = int(pct)
	}
	data.Attacks[gem] = []Attack{{Label: label, Effect: part.ID, Weapon: "mace", Damage: damage}}
	rule := data.Offence[gem]
	rule.Quality = map[string]float64{key: action.Quality[quality]}
	data.Offence[gem] = rule
}

func registerArmourSupport(gem string, part Part, family, key, stat string) {
	v, ok := data.Supports[gem]
	if !ok || part.Stats[stat] <= 0 {
		panic("Изменились условия поддержки " + part.ID)
	}
	v.Family = family
	v.Effects = map[string]float64{key: part.Stats[stat]}
	data.Supports[gem] = v
}
