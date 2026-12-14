package clientmeta

// Источник коэффициентов — части действий GGG. Удары завершения и
// срабатывания выполняет ротация, поэтому не выставляем их как варианты.
func bladeAttacks(id string) []Attack {
	chains := Actions(id)
	if len(chains) != 1 || len(chains[0].Root.Parts) == 0 {
		return nil
	}
	first := chains[0].Root.Parts[0]
	switch first.ID {
	case "ShadowAssaultPlayer", "ViperStrikePlayer", "BladeOfNightPlayer":
	default:
		return nil
	}
	damage := make(map[int]int, len(first.Damage))
	for level, v := range first.Damage {
		damage[level] = int(v)
	}
	return []Attack{{Label: "Удар кинжалом", Effect: first.ID, Weapon: "dagger", Damage: damage}}
}
