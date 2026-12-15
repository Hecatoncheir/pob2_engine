package clientmeta

func BasicAttack(effect string) bool { return basicWeapons[effect] != "" }

var basicWeapons = map[string]string{
	"Melee1HAxePlayer": "axe", "Melee1HMacePlayer": "mace", "Melee2HMacePlayer": "mace",
	"MeleeQuarterstaffPlayer": "staff", "MeleeDaggerPlayer": "dagger", "MeleeSpearPlayer": "spear", "MeleeBowPlayer": "bow",
}

// Источник коэффициентов — части действий GGG. Удары завершения и
// срабатывания выполняет ротация, поэтому не выставляем их как варианты.
func actionAttacks(id string) []Attack {
	chains := Actions(id)
	if len(chains) != 1 || len(chains[0].Root.Parts) == 0 {
		return nil
	}
	first := chains[0].Root.Parts[0]
	attack := Attack{Label: "Удар кинжалом", Effect: first.ID, Weapon: "dagger"}
	switch {
	case first.ID == "ShadowAssaultPlayer" || first.ID == "ViperStrikePlayer" || first.ID == "BladeOfNightPlayer":
	case BasicAttack(first.ID):
		if chains[0].Unused || len(chains[0].Root.Parts) != 1 {
			return nil
		}
		attack.Label, attack.Weapon = "Обычная атака", basicWeapons[first.ID]
	case first.ID == "PerforatePlayer":
		attack.Label, attack.Weapon = "Уколы и бурение", "sword"
	case first.ID == "LightningRodPlayer":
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
