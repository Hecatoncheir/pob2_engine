package clientmeta

// Источник коэффициентов — части действий GGG. Удары завершения и
// срабатывания выполняет ротация, поэтому не выставляем их как варианты.
func actionAttacks(id string) []Attack {
	chains := Actions(id)
	if len(chains) != 1 || len(chains[0].Root.Parts) == 0 {
		return nil
	}
	first := chains[0].Root.Parts[0]
	attack := Attack{Label: "Удар кинжалом", Effect: first.ID, Weapon: "dagger"}
	switch first.ID {
	case "ShadowAssaultPlayer", "ViperStrikePlayer", "BladeOfNightPlayer":
	case "Melee1HAxePlayer":
		attack.Label, attack.Weapon = "Обычный удар", "axe"
	case "PerforatePlayer":
		attack.Label, attack.Weapon = "Уколы и бурение", "sword"
	case "LightningRodPlayer":
		attack.Label, attack.Weapon, attack.Element = "Разряд", "bow", "lightning"
		attack.Conversion = first.Stats["active_skill_base_physical_damage_%_to_convert_to_lightning"]
	default:
		return primaryAttack(chains[0])
	}
	damage := make(map[int]int, len(first.Damage))
	for level, v := range first.Damage {
		damage[level] = int(v)
	}
	attack.Damage = damage
	return []Attack{attack}
}
