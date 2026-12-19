package clientmeta

// Одного тега Shapeshift недостаточно. Каналы, призыв существ и срабатывания
// тоже бывают в звериной форме, но требуют своего порядка действий.
var formAttacks = map[string]struct{ form, second string }{
	"BearMaulPlayer":              {"Bear", ""},
	"BearRampagePlayer":           {"Bear", ""},
	"BearFuryOfTheMountainPlayer": {"Bear", ""},
	"FuriousSlamPlayer":           {"Bear", "FuriousSlamEnragedPlayer"},
	"MoltenCrashPlayer":           {"Bear", "MoltenCrashFissurePlayer"},
	"LunarAssaultPlayer":          {"Wolf", ""},
	"WolfCrossSlashPlayer":        {"Wolf", "WolfCrossSlashMarkConsumedPlayer"},
	"WingBlastPlayer":             {"Wyvern", "WingBlastStunExplosionPlayer"},
	"RollingMagmaPlayer":          {"Wyvern", ""},
	"WyvernRendPlayer":            {"Wyvern", "WyvernRendEmpoweredPlayer"},
	"WyvernFlameBreathPlayer":     {"Wyvern", ""},
	"WyvernDevourPlayer":          {"Wyvern", ""},
}

func FormAttack(id string) bool {
	_, ok := formAttacks[id]
	return ok
}

func formWeapon(c Chain) string {
	if validFormAttack(c) {
		return "talisman"
	}
	return ""
}

func validFormAttack(c Chain) bool {
	a := c.Root
	rule := formAttacks[a.ID]
	if a.Kind != "attack" || !a.Has("Shapeshift") || !a.Has(rule.form) || len(c.Linked) != 0 {
		return false
	}
	if len(a.Parts) == 0 || a.Parts[0].ID != a.ID {
		return false
	}
	if rule.second == "" {
		return len(a.Parts) == 1
	}
	if len(a.Parts) != 2 || a.Parts[1].ID != rule.second {
		return false
	}
	for level := range a.Parts[0].Damage {
		if a.Parts[1].Damage[level] <= 0 {
			return false
		}
	}
	return true
}
