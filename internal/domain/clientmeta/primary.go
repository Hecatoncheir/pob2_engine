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
	case "ArcticCyclonePlayer", "WorldcutterPlayer", "FangsOfAgnarDividePlayer", "InfernalStepPlayer":
		return "two_hand_sword"
	case "FrozenLocusPlayer":
		return "staff"
	case "CrushingFearPlayer":
		return "staff"
	case "SandblastPlayer", "UniqueRendingDashPlayer":
		return "sword"
	case "BatwingBrumePlayer", "TriggeredToxicPustuleOnPoisonPlayer":
		return "dagger"
	case "RighteousDescentPlayer", "ShatteringSpitePlayer", "ElementalSiphonPlayer":
		return "spear"
	case "BonespearFieldPlayer":
		return "martial_or_unarmed"
	case "PhantasmalArrowPlayer":
		return "bow"
	case "KineticOverloadPlayer":
		return "crossbow"
	case "GuillotineDropPlayer", "SpinningInfernoPlayer":
		return "mace"
	case "SuperchargedSlamPlayer", "StarbornOnslaughtPlayer":
		return "two_hand_mace"
	case "HollowFocusPlayer":
		return "melee_or_talisman"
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
	if c.Unused {
		return nil
	}
	switch c.Root.ID {
	case "HandOfChayulaPlayer":
		return partAttack(c.Root, c.Root.Parts[0], "staff")
	case "ElementalSunderingPlayer":
		return labelledPartAttacks(c.Root, "spear", sunderingLabels)
	case "OilBarragePlayer":
		return labelledPartAttacks(c.Root, "talisman", oilBarrageLabels)
	case "TasaliosChargePlayer":
		return tasalioAttacks(c.Root)
	case "PerfectDrawPlayer":
		return labelledPartAttacks(c.Root, "sword", map[string]string{"PerfectDrawPlayer": "Рывок", "PerfectDrawSlashPlayer": "Рассечение"})
	case "PerfectSquallPlayer":
		return labelledPartAttacks(c.Root, "bow", squallLabels)
	case "TearThroughRealityPlayer":
		return tearThroughRealityAttacks(c.Root)
	case "BladeVortexPlayer":
		return bladeVortexAttacks(c.Root)
	case "MaligarosPerfectionPlayer":
		return labelledPartAttacks(c.Root, "martial", maligaroLabels)
	case "TriggeredBloodNovaFromLifeFlaskPlayer":
		return flaskBloodNovaAttacks(c.Root)
	case "CracklingPalmPlayer", "GelidPalmPlayer":
		if len(c.Root.Parts) == 2 && c.Root.Parts[0].Has("base_deal_no_damage") {
			return partAttack(c.Root, c.Root.Parts[1], "unarmed")
		}
		return nil
	}
	weapon := directWeapon(c)
	if weapon == "" {
		return nil
	}
	return partAttack(c.Root, c.Root.primaryPart(), weapon)
}

func tasalioAttacks(a Action) []Attack {
	if len(a.Parts) != 3 || a.Parts[1].ID != "TasaliosChargePlayerImplosion" || a.Parts[2].ID != "TasaliosChargePlayerExplosion" {
		return nil
	}
	strike, blast := partAttack(a, a.Parts[0], "spear"), partAttack(a, a.Parts[2], "spear")
	if len(strike) == 0 || len(blast) == 0 {
		return nil
	}
	strike[0].Label = "Выпад"
	blast[0].Label = "Взрыв"
	return []Attack{strike[0], {Label: "Притяжение", Weapon: "spear", Effect: a.Parts[1].ID}, blast[0]}
}

func tearThroughRealityAttacks(a Action) []Attack {
	if len(a.Parts) != 2 || !a.Parts[1].Has("display_fake_attack_hit_ignite") {
		return nil
	}
	dash := partAttack(a, a.Parts[0], "sword")
	if len(dash) == 0 {
		return nil
	}
	dash[0].Label = "Рывок"
	return append(dash, Attack{Label: "Разрыв", Weapon: "sword", Effect: a.Parts[1].ID})
}

func bladeVortexAttacks(a Action) []Attack {
	if len(a.Parts) != 3 || a.Parts[1].ID != "BladeVortexStormPlayer" ||
		a.Parts[2].ID != "BladeVortexDisplayOnlyDoNotEdit" {
		return nil
	}
	extraction := partAttack(a, a.Parts[0], "dagger")
	if len(extraction) == 0 {
		return nil
	}
	extraction[0].Label = "Извлечение"
	return append(extraction,
		Attack{Label: "Клинки", Weapon: "dagger", Effect: a.Parts[1].ID},
		Attack{Label: "Усиленные клинки", Weapon: "dagger", Effect: a.Parts[2].ID})
}

func partAttack(root Action, p Part, weapon string) []Attack {
	if !root.canDealDamage(p) {
		return nil
	}
	a := Attack{Label: "Основное попадание", Weapon: weapon, Effect: p.ID, Damage: map[int]int{},
		Speed: p.Stats["supplementary_stat_container_attack_speed_+%_final"]}
	if root.hasSpearfieldExplosion() {
		a.Label = "Взрыв копья"
	}
	if p.ID == "HollowFocusNovaPlayer" {
		a.Label = "Ударная волна призрачного колокола"
	}
	if p.ID == "CracklingPalmBoltPlayer" {
		a.Label = "Разряд молнии"
	}
	if p.ID == "GelidPalmBoltPlayer" {
		a.Label = "Ледяной порыв"
	}
	if !attackConversion(&a, p) {
		return nil
	}
	for level, damage := range p.Damage {
		a.Damage[level] = int(damage)
	}
	return []Attack{a}
}

func flaskBloodNovaAttacks(a Action) []Attack {
	if len(a.Parts) != 2 || !a.Parts[0].Has("triggered_on_using_life_flask") {
		return nil
	}
	hit := partAttack(a, a.Parts[0], "no_weapon")
	if len(hit) == 0 {
		return nil
	}
	hit[0].Label = "Кольцо крови"
	return append(hit, Attack{Label: "Кровавая земля", Weapon: "no_weapon", Effect: a.Parts[1].ID})
}

var sunderingLabels = map[string]string{
	"ElementalSunderingColdPlayer":      "Взрыв от заморозки",
	"ElementalSunderingFirePlayer":      "Взрыв от поджога",
	"ElementalSunderingLightningPlayer": "Взрыв от шока",
}

var maligaroLabels = map[string]string{
	"MaligarosPerfectionExtractionPlayer": "Извлечение",
	"MaligarosPerfectionProjectilePlayer": "Осколки",
}

func SunderingExplosion(id string) bool { return sunderingLabels[id] != "" }

var oilBarrageLabels = map[string]string{
	"OilBarragePlayer":          "Масляный снаряд",
	"OilBarrageEmpoweredPlayer": "Наэлектризованный снаряд",
}

var squallLabels = map[string]string{
	"PerfectSquallPlayer":      "Стрела",
	"PerfectSquallLargePlayer": "Большой шквал",
	"PerfectSquallSmallPlayer": "Малый шквал",
}

func labelledPartAttacks(a Action, weapon string, labels map[string]string) []Attack {
	var attacks []Attack
	for _, p := range a.Parts {
		label := labels[p.ID]
		if label == "" {
			continue
		}
		option := partAttack(a, p, weapon)
		if len(option) > 0 {
			option[0].Label = label
			attacks = append(attacks, option[0])
		}
	}
	return attacks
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
	if a.hasSpearfieldExplosion() {
		return a.Parts[1]
	}
	if a.ID == "HollowFocusPlayer" && len(a.Parts) == 2 && a.Parts[1].ID == "HollowFocusNovaPlayer" {
		return a.Parts[1]
	}
	if a.ID == "FrozenLocusPlayer" && len(a.Parts) == 2 && a.Parts[1].ID == "FrozenLocusExplodePlayer" {
		return a.Parts[1]
	}
	if a.ID == "TempestBellPlayer" && len(a.Parts) == 3 {
		return a.Parts[1]
	}
	return a.Parts[0]
}

func (a Action) hasSpearfieldExplosion() bool {
	if len(a.Parts) != 2 || !a.Parts[0].Has("base_deal_no_damage") || !a.Parts[1].Has("is_hazard") {
		return false
	}
	switch a.ID {
	case "SpearfieldPlayer":
		return a.Parts[1].ID == "SpearfieldHazardPlayer"
	case "BonespearFieldPlayer":
		return a.Parts[1].ID == "BonespearFieldHazardPlayer"
	}
	return false
}

func (a Action) canDealDamage(p Part) bool {
	return len(p.Damage) > 0 && (!p.Has("base_deal_no_damage") || a.ID == "SandblastPlayer")
}
