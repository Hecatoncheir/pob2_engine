package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Все параметры одной поддержки должны быть распознаны до применения.
// Общие параметры других групп разбираются в support_actions.go.
var combatOps = map[string]supportOp{
	"create_life_remnant_on_melee_kill_bleeding_enemy_%":                           when("enemyBleeding", flat("BloodDropChance")),
	"rip_support_buff_base_duration":                                               flat("BloodDropMS"),
	"rip_support_life_regeneration_rate_+%":                                        flat("BloodDropRegen"),
	"rip_support_life_remnant_creation_radius":                                     metric("BloodDropRadius"),
	"base_remnant_duration_ms":                                                     flat("DropDurationMS"),
	"create_verisium_remmant_on_kill_enemy_%":                                      flat("VerisiumOnKill"),
	"sharpened_blades_duration_ms":                                                 flat("EdgeMS"),
	"sharpened_blades_gain_%_of_damage_as_physical_on_slicing":                     flat("EdgePhysical"),
	"sharpened_blades_max_stacks":                                                  flat("EdgeCap"),
	"support_gain_X_frenzy_charges_on_dismembering_killing_blow":                   flat("FrenzyDismember"),
	"apply_coated_in_blood_on_killing_a_bleeding_enemy":                            when("enemyBleeding", flat("CoatBlood")),
	"apply_coated_in_sand_on_killing_a_blinded_enemy":                              when("enemyBlinded", flat("CoatSand")),
	"cannot_inflict_blind":                                                         flat("CannotBlind"),
	"apply_x_wind_blade_stacks_on_hit":                                             flat("WindOnHit"),
	"support_measured_speed_maximum_stacks":                                        flat("CadenceLimit"),
	"support_measured_speed_attack_speed_+%_final_per_stack":                       flat("CadenceSpeed"),
	"support_measured_speed_disabled_ms":                                           flat("CadenceDisabledMS"),
	"base_skill_gain_es_cost_%_of_mana_cost":                                       flat("ExtraShieldCost"),
	"support_derange_damage_over_time_+%_final":                                    more("Damage.dot"),
	"cannot_inflict_maim":                                                          flat("CannotMaim"),
	"consume_maim_on_hit_to_break_%_armour":                                        when("enemyMaimed", flat("MaimBreak")),
	"support_sand_disk_break_X_armour_on_hit":                                      flat("DiskBreak"),
	"supported_sand_disks_are_imbued_with_lightning":                               metric("LightningSand"),
	"sand_disk_non_skill_physical_damage_%_to_gain_as_lightning":                   flat("DiskLightning"),
	"support_impact_shockwave_base_non_slam_aftershock_on_heavy_stun_radius":       flat("ImpactRadius"),
	"attacks_roll_crits_twice":                                                     flat("BifurcateCrit"),
	"maximum_critical_strike_chance_is_%_from_support_garukhans_resolve":           flat("CritCap"),
	"active_skill_requires_X_glory":                                                flat("SupportGlory"),
	"active_skill_generates_%_of_life_spent_as_glory":                              flat("GloryPerLife"),
	"active_skill_generates_mp_%_glory_per_attack_hit":                             flat("GloryPerAttack"),
	"support_zerphis_legacy_area_of_effect_+%":                                     inc("SkillArea"),
	"support_zerphis_legacy_damage_+%_final":                                       more("Damage"),
	"support_meginord_damage_+%_final":                                             more("Damage"),
	"support_hits_inflict_sundered_armour_on_hit":                                  flat("SunderOnHit"),
	"support_medveds_felling_attack_speed_+%_per_5_rage":                           flat("SpeedPerRageStep"),
	"support_medveds_felling_gain_x%_of_maximum_rage_on_melee_hit":                 together(flat("RageMaxOnHit"), fixed("UsesRage", 1)),
	"support_medveds_felling_lose_x%_of_life_per_5_rage_on_skill_use":              flat("LifePerRageStep"),
	"critical_strike_chance_+%_per_5_rage":                                         together(flat("CritPerRageStep"), fixed("UsesRage", 1)),
	"lose_%_of_maximum_rage_on_dealing_critical_strike":                            flat("LoseRageCrit"),
	"support_infernal_ancestors_spells_have_ancestral_boost_when_cast_interval_ms": flat("SpellAncestorInterval"),
	"spells_consume_x_endurance_charges_to_become_ancestrally_boosted":             flat("SpellAncestorCost"),
	"base_skill_ward_cost_as_%_of_life_and_mana_cost":                              flat("CostAsWard"),
	"support_scouring_flame_ignite_effect_+%_final":                                more("IgniteMagnitude"),
	"support_scouring_flame_ignite_art_variation":                                  metric("ScouringFlame"),
}

type combatUse struct {
	reprieveReady float64
	cadence
	medved                                          bool
	shieldSpent, impact, impactRadius, medvedDenied float64
	gloryMeter
	boosts, boostNext, lostLife, lostRage, peakSpeed float64
	critical                                         remainder
}

func (u *combatUse) report(s map[string]float64, prefix string) {
	u.cadence.report(s, prefix)
	if u.impactRadius > 0 {
		s[prefix+"StunWaves"] = u.impact
		s[prefix+"StunWaveRadius"] = u.impactRadius
	}
	if u.shieldSpent > 0 {
		s[prefix+"DerangeShieldSpent"] = u.shieldSpent
	}
	if u.medvedDenied > 0 {
		s[prefix+"MedvedMisses"] = u.medvedDenied
	}
	if u.need > 0 {
		s[prefix+"GloryRequired"] = u.need
		s[prefix+"GloryRemaining"] = u.current
		s[prefix+"GloryGenerated"] = u.earned
		s[prefix+"GlorySpent"] = u.spent
		s[prefix+"GloryLost"] = u.lost
		if u.kept > 0 {
			s[prefix+"GloryKept"] = u.kept
		}
	}
	if u.boosts > 0 {
		s[prefix+"AncestralCasts"] = u.boosts
		s[prefix+"AncestralAreaIncreasePct"] = 25
	}
	if u.peakSpeed > 0 {
		s[prefix+"RageSpeedPeakPct"] = u.peakSpeed
		s[prefix+"RageLifeLost"] = u.lostLife
	}
	if u.lostRage > 0 {
		s[prefix+"RageLostOnCrit"] = u.lostRage
	}
}

func (p *rotationPlan) prepareCombatSupports(m build.Model, r *calculation.Result) {
	f := p.fight
	for _, g := range p.groups {
		f.setupCosts(g, r)
		f.prepareGuardSupport(m, r, g)
		f.allyGuard(g)
		f.preparePower(m, r, g)
		f.prepareBurn(m, r, g.supportOwner())
		g.support.cry.setup(g)
		f.prepareCryEcho(g, m, r)
		if trackWeaponStates(g) {
			f.gems.track = true
		}
		f.prepareWardCost(r, g)
		if g.bonus("SupportGlory") > 0 {
			g.support.combat.gloryMeter = newGloryMeter(m, g)
			f.conditional = append(f.conditional, g)
			assumption(r, "support.glory", "Слава каждой группы накапливается от других умений. Задайте начальную славу или добавьте источник. Для попаданий по одной цели действует интервал 0,5 с.")
		}
	}
}

func (f *fight) useCombatSupport(g *damageGroup) {
	u := &g.support
	state := &u.combat
	state.spend()
	f.slowAttacker(g)
	state.cadence.apply(g, f.now)
	f.medved(g)
	u.ancestral = f.boostSpell(g)
	if u.ancestral {
		state.boosts++
	}
	steps := math.Floor(f.rage.current / 5)
	if steps <= 0 {
		return
	}
	if pct := g.bonus("CritPerRageStep"); pct > 0 && !g.damage.Mods.Resolve("CritChanceFinal", nil).Known {
		// Прибавка к шансу входит в общую сумму увеличений, а не в множители.
		inc := g.damage.Mods.Resolve("CritChance", nativeScope(g)).Increased
		u.critMore += steps * pct * (100 + u.critMore) / max(1, 100+inc)
	}
}

func nativeScope(g *damageGroup) modifier.Scope {
	return modifier.Scope{"spell": clientmeta.IsSpell(g.id), "attack": clientmeta.HasTag(g.id, "Attack"), "melee": clientmeta.HasTag(g.id, "Melee"), "projectile": clientmeta.HasTag(g.id, "Projectile")}
}

// Дополнительная цена зависит от запаса свирепости перед атакой.
// Без запаса жизни атака проходит обычным образом, без бонусов поддержки.
func (f *fight) medved(g *damageGroup) {
	if g.bonus("RageMaxOnHit") == 0 {
		return
	}
	state := &g.support.combat
	steps := math.Floor(f.rage.current / 5)
	cost := math.Floor(g.damage.Stats["Life"] * g.bonus("LifePerRageStep") * steps / 100)
	state.medved = cost <= f.life.current && (cost == 0 || g.bonus("LockLife") == 0)
	if !state.medved {
		state.medvedDenied++
		return
	}
	state.lostLife += cost
	f.life.spend(cost)
	f.fromLifeCost(g, cost)
	speed := steps * g.bonus("SpeedPerRageStep")
	state.peakSpeed = max(speed, state.peakSpeed)
	inc := g.damage.Mods.Resolve("Speed", nativeScope(g)).Increased
	g.support.faster += speed * (100 + g.support.faster) / max(1, 100+inc)
}

func (f *fight) hitRage(g *damageGroup) float64 {
	v := g.bonus("RageOnMeleeHit")
	if !g.minion {
		v += g.bonus("RageOnHit")
	}
	if g.support.combat.medved {
		v += f.rage.cap * g.bonus("RageMaxOnHit") / 100
	}
	return v
}

// KeywordPopups, AncestralBoost, клиент 27398086. На чары действует
// бонус урона и площади. Отражения предков создают только удары ближнего боя.
func (f *fight) boostSpell(g *damageGroup) bool {
	s := &g.support.combat
	if interval := g.bonus("SpellAncestorInterval"); interval > 0 && f.now+timeEpsilon >= s.boostNext {
		s.boostNext = f.now + interval/1000
		return true
	}
	n := g.bonus("SpellAncestorCost")
	return n > 0 && f.charges.pools[endurance].current >= n && f.charges.consume(g, endurance, n) == n
}

func (f *fight) combatHit(g *damageGroup, hits float64) {
	if hits <= 0 {
		return
	}
	f.rewards.onHit(f, g, hits)
	if len(f.conditional) > 0 && clientmeta.HasTag(g.id, "Attack") {
		for _, other := range f.conditional {
			if other != g {
				other.support.combat.attack(f.now, hits, f.charges.enemyPower)
			}
		}
	}
	if pct := g.bonus("LoseRageCrit"); pct > 0 && g.support.combat.critical.take(hits*g.damage.Stats["CritChance"]/100) > 0 {
		lost := min(f.rage.current, f.rage.cap*pct/100)
		g.support.combat.lostRage += lost
		f.rage.current -= lost
	}
}

func (f *fight) prepareWardCost(r *calculation.Result, g *damageGroup) {
	if g.bonus("CostAsWard")+g.bonus("MaxWardCostPct") > 0 {
		f.rewards.wardSupport = true
		f.chainState.capacity = r.Stats["MaxRunicWard"]
		f.chainState.regen = r.Stats["RunicWardRegen"]
		f.chainState.ward = f.chainState.capacity
		if g.damage.Stats["WardCost"] > f.chainState.capacity {
			assumption(r, "support.ward", "Стоимость в рунической защите превышает доступный запас. Применение будет пропущено.")
		}
	}
}
