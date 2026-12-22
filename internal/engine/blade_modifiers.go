package engine

import (
	"math"
	"regexp"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

var maxDarknessLine = regexp.MustCompile(`^\+([0-9]+) (?:to maximum darkness|к максимуму тьмы)$`)

func shadeProperty(line, source string) modifier.List {
	var mods modifier.List
	if v := maxDarknessLine.FindStringSubmatch(line); v != nil {
		return flatProperty("MaxDarkness", v[1], source)
	}
	switch line {
	case "40% увеличение шанса критического удара умениями нападения из засады", "40% increased critical hit chance with ambushing skills":
		mods.Add("AmbushCrit", modifier.Increase, 40, source)
	case "тени не могут получить урон от врагов, пока на вас не надет шлем", "shades cannot be damaged by enemies while you have no helmet equipped":
		mods.Add("ProtectShadesWithoutHelmet", modifier.Base, 1, source)
	case "длительность теней бесконечна", "shades have infinite duration":
		mods.Add("InfiniteShades", modifier.Base, 1, source)
	}
	return mods
}

func bladeProperties(r *calculation.Result) {
	s, mods := r.Stats, r.Modifiers
	base := func(k string) float64 { return mods.Resolve(k, nil).Base }
	s["MaxDarkness"] = 30 + base("MaxDarkness")
	wardProperties(r)
	s["LifeOnKillPct"] = base("LifeOnKillPct")
	s["ManaOnCriticalKill"] = base("ManaOnCriticalKill")
	s["IncomingUnluckyPct"] = base("IncomingUnlucky")
	s["ExtraCooldownUses"] = base("ExtraCooldownUses")
	s["ComboChancePct"] = mods.Resolve("ComboChance", nil).Increased
	s["ComboLossFactor"] = mods.Resolve("ComboLoss", nil).Apply(1, modifier.Exact)
	s["DaggerReachBonus"] = base("DaggerReach")
	s["ProjectileSpeedPct"] = mods.Resolve("ProjectileSpeed", nil).Increased
	s["LightRadiusPct"] = mods.Resolve("LightRadius", nil).Increased
}

func setupBlades(m build.Model, r *calculation.Result, main, off equipment, g build.Gem, source string) {
	s := r.Stats
	s["MainHandCrit"] = main.weapon.Crit
	if off.matchesWeapon("dagger") {
		recordOffHand(s, *main.weapon, *off.weapon)
		basicLocalDamage(r, false)
	}
	part := clientmeta.Actions(g.ID)[0].Root.Parts[0]
	if part.Has("global_poison_on_hit") {
		r.Modifiers.Add("PoisonChance", modifier.Base, 100, source)
		amount := part.Stats["active_skill_poison_effect_+%_final"] + s["QualityPoison"]
		r.Modifiers.Add("PoisonMagnitude", modifier.More, amount, source)
		if s["OffHandSpeed"] > 0 {
			r.Modifiers.Add("ExtraPoison", modifier.Base, part.Stats["number_of_additional_poison_stacks_while_dual_wielding"], source)
		}
	}
	if s["OffHandSpeed"] > 0 {
		r.Modifiers.Add("Speed.attack", modifier.More, part.Stats["active_skill_attack_speed_+%_final_while_dual_wielding"], source)
		r.Modifiers.Add("Damage.attack", modifier.More, part.Stats["active_skill_damage_+%_final_while_dual_wielding"], source)
	}
	s["BladeDistance"] = configured(m, "enemyDistance", 2)
}

func attackSupport(r *calculation.Result, g build.Gem, source, id string) bool {
	chains := clientmeta.Actions(g.ID)
	if len(chains) != 1 || len(chains[0].Root.Parts) != 1 || len(clientmeta.Attacks(id)) == 0 {
		return false
	}
	p := chains[0].Root.Parts[0]
	if clientmeta.HasTag(id, "IsTempestBell") && comboSupport(r, p, source) {
		return true
	}
	if seriesSupport(r, p, source, clientmeta.Attacks(id)[0].Effect) {
		return true
	}
	return meleeSupport(r, p, source)
}

func seriesSupport(r *calculation.Result, p clientmeta.Part, source, effect string) bool {
	if v := p.Stats["support_shade_maximum_life_+%_final"]; v > 0 && effect == shadowAssault {
		r.Modifiers.Add("ShadeLife", modifier.More, v, source)
		r.Modifiers.Add("ShadeElementalResistance", modifier.Base, p.Stats["support_shade_all_elemental_resistance_%"], source)
		return true
	}
	if p.Has("final_strike_is_ancestrally_boosted") && effect == "PerforatePlayer" {
		r.Stats["AncestralFinal"] = 1
		assumption(r, source, "Два духа повторяют завершающий удар по выбранной цели с половинным уроном. Время контакта при бурении одинаково для героя и духов.")
		return true
	}
	if p.Has("repeat_last_step_of_combo_attack") && (effect == shadowAssault || effect == "PerforatePlayer") {
		r.Stats["RepeatFinalStrike"] = 1
		r.Stats["NonFinalSpeedPct"] = p.Stats["support_crescendo_non_final_strike_attack_speed_+%"]
		return true
	}
	return false
}

func meleeSupport(r *calculation.Result, p clientmeta.Part, source string) bool {
	if v := p.Stats["support_close_combat_attack_damage_+%_final_from_distance"]; v > 0 {
		r.Modifiers.Add("CloseCombat", modifier.Base, v, source)
		return true
	}
	if v := p.Stats["support_brutality_physical_damage_+%_final"]; v > 0 && p.Has("deal_no_elemental_damage") && p.Has("base_deal_no_chaos_damage") {
		r.Modifiers.Add("Damage.physical", modifier.More, v, source)
		r.Modifiers.Add("Damage.elemental", modifier.More, -100, source)
		r.Modifiers.Add("Damage.chaos", modifier.More, -100, source)
		return true
	}
	if v := p.Stats["non_skill_base_all_damage_%_to_gain_as_physical"]; v > 0 && p.Stats["support_steel_infusion_elemental_damage_+%_final"] < 0 {
		r.Modifiers.Add("GainPhysical", modifier.Base, v, source)
		r.Modifiers.Add("Damage.elemental", modifier.More, p.Stats["support_steel_infusion_elemental_damage_+%_final"], source)
		return true
	}
	return false
}

// Шкала Close Combat в PoB 0.26.0, Data/Skills/sup_dex.lua. Расстояние здесь в метрах.
func proximityBonus(m build.Model, maximum float64) float64 {
	distance := configured(m, "enemyDistance", 2)
	return maximum * min(1, max(0, (3.5-distance)/2.5))
}

func applyProximity(m build.Model, r *calculation.Result) {
	maxBonus := r.Modifiers.Resolve("CloseCombat", nil).Base
	if maxBonus <= 0 {
		return
	}
	bonus := proximityBonus(m, maxBonus)
	r.Stats["CloseCombatPct"] = bonus
	r.Modifiers.Add("Damage.attack", modifier.More, bonus, "condition.distance")
	if m.Config["enemyDistance"].Value == "" {
		assumption(r, "config.enemyDistance", "Для «Боя вплотную» принято расстояние 2 м. Его можно изменить в условиях.")
	}
}

func wardProperties(r *calculation.Result) {
	s, mods := r.Stats, r.Modifiers
	base := func(k string) float64 { return mods.Resolve(k, nil).Base }
	ward := math.Floor((base("BodyBaseArmour")+base("BodyBaseEvasion"))/5) * base("WardFromDefence")
	ward += math.Floor(base("BodyBaseEnergyShield")/5) * base("WardFromShield")
	s["MaxRunicWard"] = mods.Resolve("RunicWard", nil).Apply(ward, modifier.Floor)
	s["RunicWardRegen"] = s["MaxRunicWard"] * .05
}
