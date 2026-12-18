package clientmeta

// Вкладка задаёт семейство оружия только для прямых атак. Для формы,
// щита, срабатывания и других способов нанесения урона нужны свои правила.
var weaponTab = map[int]string{2: "bow", 3: "sword", 4: "dagger", 6: "mace", 8: "spear", 10: "staff"}

// Бросок смеси использует собственные скорость и диапазон урона.
func (a Action) FlaskThrow() bool {
	if len(a.Parts) == 0 {
		return false
	}
	p := a.Parts[0]
	return a.Kind == "attack" && p.Stats["flask_throw_base_charges_used"] > 0 && p.Stats["main_hand_base_weapon_attack_duration_ms"] > 0 && p.Has("replace_main_hand_unarmed_attack_stats_with_nothing_type")
}

func directWeapon(c Chain) string {
	if c.Unused {
		return ""
	}
	if c.Root.FlaskThrow() {
		return "concoction"
	}
	a := c.Root
	switch a.ID {
	case "CyclonePlayer":
		return "cyclone_swords"
	case "ArcticCyclonePlayer":
		return "two_hand_sword"
	case "FrozenLocusPlayer":
		return "staff"
	case "SandblastPlayer":
		return "sword"
	case "RighteousDescentPlayer", "ShatteringSpitePlayer":
		return "spear"
	case "PhantasmalArrowPlayer":
		return "bow"
	case "GuillotineDropPlayer":
		return "mace"
	case "ShieldChargePlayer", "ResonatingShieldPlayer", "ShieldThrowPlayer":
		return "shield"
	}
	if FormAttack(a.ID) {
		return formWeapon(c)
	}
	if a.ID == "DetonatingArrowPlayer" {
		return "bow"
	}
	if a.Has("PerfectTiming") {
		return TimedWeapon(a.ID)
	}
	return categoryWeapon(c)
}
func categoryWeapon(c Chain) string {
	a := c.Root
	if a.Kind != "attack" || len(c.Categories) != 1 || len(a.Parts) == 0 {
		return ""
	}
	for _, tag := range []string{"ShieldSkill", "HasReservation", "Meta", "ThrowsTrap", "Triggered", "CreatesMinion", "OngoingSkill", "Channel"} {
		if a.Has(tag) {
			return ""
		}
	}
	return weaponTab[c.Categories[0]]
}

func primaryAttack(c Chain) []Attack {
	weapon := directWeapon(c)
	if weapon == "" {
		return nil
	}
	p := c.Root.primaryPart()
	if !c.Root.canDealDamage(p) {
		return nil
	}
	a := Attack{Label: "Основное попадание", Weapon: weapon, Effect: p.ID, Damage: map[int]int{},
		Speed: p.Stats["supplementary_stat_container_attack_speed_+%_final"]}
	if !attackConversion(&a, p) {
		return nil
	}
	for level, damage := range p.Damage {
		a.Damage[level] = int(damage)
	}
	return []Attack{a}
}

func attackConversion(a *Attack, p Part) bool {
	if p.ID == "ShatteringSpitePlayer" {
		a.Label = "Взрыв кровавых копий"
		a.SplitConversion = map[string]float64{
			"fire":      p.Stats["active_skill_base_physical_damage_%_to_convert_to_fire"],
			"lightning": p.Stats["active_skill_base_physical_damage_%_to_convert_to_lightning"],
		}
		return true
	}
	for _, element := range []string{"cold", "lightning", "fire", "chaos"} {
		pct := p.Stats["active_skill_base_physical_damage_%_to_convert_to_"+element]
		if pct <= 0 {
			continue
		}
		if a.Element != "" || pct > 100 {
			return false
		}
		a.Element, a.Conversion = element, pct
	}
	return true
}

func (a Action) primaryPart() Part {
	if a.ID == "FrozenLocusPlayer" && len(a.Parts) == 2 && a.Parts[1].ID == "FrozenLocusExplodePlayer" {
		return a.Parts[1]
	}
	if a.ID == "TempestBellPlayer" && len(a.Parts) == 3 {
		return a.Parts[1]
	}
	return a.Parts[0]
}

func (a Action) canDealDamage(p Part) bool {
	return len(p.Damage) > 0 && (!p.Has("base_deal_no_damage") || a.ID == "SandblastPlayer")
}
