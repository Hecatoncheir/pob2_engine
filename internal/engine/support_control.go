package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"math"
)

// Порог зависит от редкости цели. Поддержка с ограничением по редкости
// не даёт добивание обычных и волшебных целей.
func prepareCull(m build.Model, r *calculation.Result) {
	b := func(name string) float64 { return r.Modifiers.Resolve(name, nil).Base }
	empowered := b("EmpoweredCull") > 0 && m.Config["empoweredAttack"].Value == "true"
	if b("IntrinsicCullStrike")+b("CullStrikePower")+b("CullStrikeFrenzy")+b("CullRareUnique") == 0 && !empowered && b("RecoverManaCull")+b("RecoverLifeCull")+b("ThrillMS")+b("AmanamuChance") == 0 {
		return
	}
	rank := enemyRank(m)
	if !(empowered || b("Cull") > 0 || rank >= 2 && b("CullRareUnique") > 0) {
		return
	}
	threshold := effectiveCullThreshold(r, clientmeta.Hazards().Cull[rank], b("CullBonus"))
	r.Stats["CullThresholdPct"] = threshold
	r.Stats["SupportCullLifePct"] = configured(m, "enemyLifePct", 100)
	assumption(r, "target.cull", "Порог проверяется перед попаданием. Учитывается одно добивание цели за бой, без прибавки к DPS.")
}

func onSet(n int, op supportOp) supportOp {
	return func(a supportAction, v float64) {
		if max(1, a.m.WeaponSet) == n {
			op(a, v)
		}
	}
}
func poiseStun(a supportAction, v float64) {
	more("StunBuildup")(a, v*a.input("playerStunPct")/100)
}
func poiseMax(a supportAction, v float64) {
	if a.input("playerStunPct") > 0 {
		more("DamageMax.attack")(a, v)
	}
}
func supportControl(m build.Model, r *calculation.Result) {
	prepareCull(m, r)
	if p := r.Modifiers.Resolve("PerfectWindow", nil); p.Known {
		r.Stats["PerfectWindowMultiplier"] = p.Apply(1, modifier.Exact)
		r.Stats["PerfectWindowMS"] = p.Apply(configured(m, "perfectWindowMS", 0), modifier.Exact)
	}
	mods, s := r.Modifiers, r.Stats
	if mods.Resolve("CanElectrocute", nil).Known && !mods.Resolve("CannotElectrocute", nil).Known && s["ElectrocuteMultiplier"] == 0 {
		s["ElectrocuteMultiplier"] = mods.Resolve("ElectrocuteBuildup", nil).Apply(1, modifier.Exact)
	}
	if p := mods.Resolve("PinDuration", nil); p.Known {
		s["PinDurationMultiplier"] = p.Apply(1, modifier.Exact)
		s["PinDurationSeconds"] = p.Apply(configured(m, "pinSeconds", 0), modifier.Exact)
	}
	if v := mods.Resolve("NoStun", nil); v.Known {
		s["CannotStun"] = 1
	}
	if v := mods.Resolve("PinPhysical", nil); v.Known && !mods.Resolve("CannotPin", nil).Known {
		s["CanPin"] = 1
	}
}

// Базовый шанс кровотечения может дать само умение после разбора поддержек.
func swapAilmentChance(r *calculation.Result) {
	mods := r.Modifiers
	if mods.Resolve("SwapAilmentChance", nil).Known {
		bleed := mods.Resolve("BleedChance", nil).Base
		poison := mods.Resolve("PoisonChance", nil).Base
		r.Modifiers.Add("PoisonChance", modifier.Base, bleed-poison, "support.swap")
		r.Modifiers.Add("BleedChance", modifier.Base, poison-bleed, "support.swap")
	}
}

func (g *damageGroup) controlRate(s map[string]float64, prefix string, hits, rate float64) float64 {
	if g.damage.Stats["CanPin"] > 0 {
		pct := g.damage.Mods.Resolve("PinBuildup", nil).Apply(1, modifier.Exact)
		pin := g.damage.PhysicalHits(1) * hits / max(1e-9, g.damage.DirectHits()) * pct
		s[prefix+"PinPerSecond"] = pin
		s["RotationPinPerSecond"] += pin
		return 0
	}
	if g.damage.Stats["CannotStun"] > 0 {
		s["StunPrimingPerSecond"] += rate
		return 0
	}
	every := g.bonus("RuthlessInterval")
	if every <= 0 || g.strikes <= 0 {
		return rate
	}
	count := math.Floor(g.strikes / every)
	s[prefix+"RuthlessHits"] = count
	return rate * (1 + count/g.strikes*g.bonus("RuthlessStun")/100)
}

var controlOps = map[string]supportOp{
	"active_skill_electrocute_duration_+%_final":                                           more("ElectrocuteDuration"),
	"targets_electrocuted_by_you_gain_1_jolt_per_second":                                   flat("JoltPerSecond"),
	"jolt_lightning_damage_taken_+%_per_stack":                                             flat("JoltLightningTaken"),
	"active_skill_can_overload":                                                            flat("CanOverload"),
	"active_skill_show_overload_range":                                                     metric("OverloadMarker"),
	"support_rigwald_attack_speed_+%_in_weapon_set_one":                                    onSet(1, inc("Speed.attack")),
	"support_rigwald_attack_speed_+%_in_weapon_set_two":                                    onSet(2, inc("Speed.attack")),
	"support_rigwald_damage_+%_final_in_weapon_set_one":                                    onSet(1, more("Damage")),
	"support_rigwald_damage_+%_final_in_weapon_set_two":                                    onSet(2, more("Damage")),
	"empowered_skills_treat_enemy_resistances_as_negated_on_elemental_damage_hit_%_chance": when("empoweredAttack", flat("InvertResistance")),
	"pinned_enemies_have_physical_damage_taken_+%":                                         when("enemyPinned", flat("PinnedPhysicalTaken")),
	"pinned_enemies_have_enemy_critical_strike_chance_+%_against_self":                     when("enemyPinned", inc("CritChance")),
	"pinned_enemies_take_X_armour_break_when_hit":                                          when("enemyPinned", flat("PinBreak")),
	"armour_break_physical_damage_%_dealt_as_armour_break_vs_parried_enemies":              when("enemyParried", flat("ParriedBreak")),
	"support_rupture_aggravate_bleeding_on_hitting_heavy_stunned_enemy":                    when("enemyHeavyStunned", fixed("AggravateOnInflict", 100)),
	"aggravate_bleeding_on_pin_chance_%":                                                   when("enemyPinned", flat("AggravateOnInflict")),
	"base_lightning_damage_can_electrocute":                                                flat("CanElectrocute"),
	"support_pinned_pin_duration_+%_final":                                                 more("PinDuration"),
	"support_pin_pin_duration_+%_final":                                                    more("PinDuration"),
	"support_pin_pin_buildup_+%_final":                                                     more("PinBuildup"),
	"support_pin_spell_pinned_art_variation":                                               metric("PinArt"),
	"support_pin_physical_damage_can_pin":                                                  flat("PinPhysical"),
	"support_pin_buildup_pin_instead_of_stun":                                              flat("NoStun"),
	"support_hit_damage_stun_multiplier_+%_final_from_current_poise":                       poiseStun,
	"support_max_attack_damage_+%_final_if_current_poise_is_nonzero":                       poiseMax,
	"support_brink_hit_damage_stun_multiplier_+%_final":                                    more("StunBuildup"),
	"cannot_cause_stun_but_allow_stun_buildup":                                             flat("NoStun"),
	"support_ruthless_big_hit_max_count":                                                   flat("RuthlessInterval"),
	"support_ruthless_big_hit_stun_damage_+%_final":                                        flat("RuthlessStun"),
	"base_bleed_chance_is_poison_chance_instead":                                           flat("SwapAilmentChance"),
	"base_poison_chance_is_bleed_chance_instead":                                           flat("SwapAilmentChance"),
	"culling_strike_vs_rare_or_unique_enemy":                                               flat("CullRareUnique"),
	"support_culling_strike_threshold_+%_on_cull_for_seconds_from_code":                    flat("CullBonus"),
	"support_empowered_culling_strike":                                                     flat("EmpoweredCull"),
	"recover_%_maximum_mana_on_cull":                                                       flat("RecoverManaCull"),
	"recover_%_maximum_life_on_cull":                                                       flat("RecoverLifeCull"),
}
