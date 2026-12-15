package clientmeta

// Вкладка задаёт семейство оружия только для прямых атак. Для формы,
// щита, срабатывания и других способов нанесения урона нужны свои правила.
var weaponTab = map[int]string{2: "bow", 3: "sword", 4: "dagger", 6: "mace", 8: "spear", 10: "staff"}

func directWeapon(c Chain) string {
	a := c.Root
	if c.Unused || a.Kind != "attack" || len(c.Categories) != 1 || len(a.Parts) == 0 {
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
	p := c.Root.Parts[0]
	if len(p.Damage) == 0 || p.Has("base_deal_no_damage") {
		return nil
	}
	a := Attack{Label: "Основное попадание", Weapon: weapon, Effect: p.ID, Damage: map[int]int{},
		Speed: p.Stats["supplementary_stat_container_attack_speed_+%_final"]}
	for _, element := range []string{"cold", "lightning", "fire", "chaos"} {
		pct := p.Stats["active_skill_base_physical_damage_%_to_convert_to_"+element]
		if pct <= 0 {
			continue
		}
		if a.Element != "" || pct > 100 {
			return nil
		}
		a.Element, a.Conversion = element, pct
	}
	for level, damage := range p.Damage {
		a.Damage[level] = int(damage)
	}
	return []Attack{a}
}
