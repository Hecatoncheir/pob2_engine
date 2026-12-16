package clientmeta

func BasicAttack(effect string) bool { return basicWeapons[effect] != "" }

var basicWeapons = map[string]string{
	"MeleeUnarmedPlayer": "unarmed", "MeleeFlailPlayer": "flail", "MeleeClawPlayer": "claw",
	"Melee1HSwordPlayer": "one_hand_sword", "Melee2HSwordPlayer": "two_hand_sword", "MeleeSwordShieldPlayer": "sword_shield",
	"MeleeSwordSwordPlayer": "dual_sword", "MeleeDaggerDaggerPlayer": "dual_dagger",
	"MeleeAxeAxePlayer": "dual_axe", "MeleeMaceMacePlayer": "dual_mace", "MeleeClawClawPlayer": "dual_claw",
	"Melee2HAxePlayer": "two_hand_axe", "MeleeSpearOffHandPlayer": "off_hand_spear", "SpearThrowPlayer": "spear",
	"Melee1HAxePlayer": "axe", "Melee1HMacePlayer": "mace", "Melee2HMacePlayer": "mace",
	"MeleeQuarterstaffPlayer": "staff", "MeleeDaggerPlayer": "dagger", "MeleeSpearPlayer": "spear", "MeleeBowPlayer": "bow",
}

// Вариант «меч и щит» использует ту же первую часть, что и один меч.
// Состав рук задаёт корневое действие, урон каждой части — её шкала.
func validBasicParts(a Action) bool {
	p := a.Parts
	switch a.ID {
	case "MeleeSwordShieldPlayer", "MeleeSwordSwordPlayer", "Melee1HSwordPlayer", "Melee2HSwordPlayer":
		return len(p) == 4 && p[1].ID == "MeleeReadiedSlashPlayer" && p[2].ID == "MeleeReadiedSlashBloodPlayer" && p[3].ID == "MeleeReadiedSlashSandPlayer"
	case "SpearThrowPlayer":
		return len(p) == 2 && p[1].ID == "SpearThrowFrenzyChargePlayer"
	default:
		return len(p) == 1
	}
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
	case BasicAttack(chains[0].Root.ID):
		root := chains[0].Root
		if chains[0].Unused || !validBasicParts(root) {
			return nil
		}
		attack.Label, attack.Weapon = "Обычная атака", basicWeapons[root.ID]
		if first.ID == "SpearThrowPlayer" {
			attack.Label = "Бросок копья"
		}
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
