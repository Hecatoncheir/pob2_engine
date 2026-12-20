package engine

import (
	"maps"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func (f *fight) chargeSupports(g *damageGroup) {
	u := &g.support
	u.faster = 0
	u.critMore = 0
	if pct := g.bonus("FrenzySpeed"); pct > 0 && f.charges.pools[frenzy].current >= 1 {
		u.faster = pct * f.charges.consume(g, frenzy, 1)
	}
	if pct := g.bonus("PowerCrit"); pct > 0 && f.charges.pools[power].current >= 1 {
		u.critMore = pct * f.charges.consume(g, power, 1)
	}
	if threshold := g.bonus("RageThreshold"); threshold > 0 && f.rage.spent-u.grudgeSpent >= threshold {
		f.rage.restore(g.bonus("RageAfterSpending"))
		u.grudgeSpent = f.rage.spent
	}
}

func (g *damageGroup) empoweredCritical(d native.SkillDamage, weight float64) native.SkillDamage {
	if g.support.critMore <= 0 {
		return d
	}
	before := d.Stats["CritChance"]
	after := min(100, before*(1+g.support.critMore/100))
	bonus := d.Stats["CritBonus"] / 100
	factor := (100 + after*bonus) / max(.01, 100+before*bonus)
	g.support.critWeight += weight * (factor - 1)
	g.support.critUses += after - before
	d = d.Scaled(factor)
	if factor == 1 {
		d.Stats = maps.Clone(d.Stats)
	}
	d.Stats["CritChance"] = after
	return d
}

func (f *fight) strikeImpale(g *damageGroup) {
	d := &g.damage
	if g.bonus("NoImpaleExtraction") > 0 {
		f.crystalImpale(g)
		return
	}
	count := int(g.bonus("SupportImpales"))
	if g.bonus("CannotImpale") > 0 {
		count = 0
	}
	v := &f.hazards.impales
	if count == 0 && len(v.stored) == 0 {
		return
	}
	landed := int(g.support.impaleHits.take(d.ExpectedHits()))
	if landed == 0 {
		return
	}
	if count > 0 {
		v.extraLimit = int(g.bonus("MaxImpales"))
		magnitude := d.Mods.Resolve("ImpaleMagnitude", nil)
		if clientmeta.IsSpell(g.id) {
			magnitude.Increased += d.Mods.Resolve("SpellImpaleMagnitude", nil).Increased
		}
		mult := magnitude.Apply(1, modifier.Exact)
		f.darkImpales(d.Stats["PhysicalAverage"], count*landed)
		v.add(d.Stats["PhysicalAverage"]*clientmeta.Hazards().ImpalePct/100*mult, count*landed)
		return
	}
	if !g.grantedAttack && !clientmeta.HasTag(g.id, "Attack") && g.bonus("ExtraImpalesExtracted") == 0 {
		return
	}
	extra, n := v.take(f.now, landed*(1+int(g.bonus("ExtraImpalesExtracted")))+int(v.bonus.take(float64(landed)*g.bonus("ExtraImpaleChance")/100)))
	f.reduceImpaledRegen(g, n)
	if extra > 0 {
		d.Stats = maps.Clone(d.Stats)
		perHit := extra / max(1e-9, d.ExpectedHits())
		d.AddFixedPhysical(perHit)
		g.extractedImpale += perHit
	}
}

func (f *fight) cascadeSupport(g *damageGroup, factor float64) {
	if g.automatic || factor <= 0 {
		return
	}
	n := int(g.bonus("CascadeSides")) * 2
	if n == 0 {
		return
	}
	hits := min(f.cascade.overlap, n)
	g.support.extraAreas += float64(n)
	for range hits {
		f.strikeOnce(g, factor*(1+g.bonus("CascadeDamage")/100))
		if g.bonus("CascadeDamage") != 0 {
			f.placeAftershockGround(g)
			g.aftershocks++
		}
	}
	g.support.overlaps += float64(hits)
}

func (g *damageGroup) prepareChargedShot(f *fight) {
	if v := g.bonus("ChargedShotPeriod"); v > 0 && math.Mod(g.uses+1, v) == 0 {
		f.mana.restore(g.bonus("ChargedMana") * g.damage.Stats["ManaCost"] / 100)
		g.support.shot = true
		g.support.chargedShots++
	} else {
		g.support.shot = false
	}
}

func (g *damageGroup) lightningShot(d native.SkillDamage) native.SkillDamage {
	pct := g.flask.lightning
	if g.support.shot {
		pct += g.bonus("ChargedLightning")
	}
	if pct == 0 {
		return d
	}
	v := pct * d.Stats["AverageDamage"] / 100
	d.Stats = maps.Clone(d.Stats)
	d.Stats["LightningAverage"] += v
	d.Stats["AverageDamage"] += v
	g.support.extraLightning += v
	return d
}

func cascadeArea(key string) supportOp {
	return func(a supportAction, v float64) {
		a.r.Stats[key] = v
		assumption(a.r, a.source, "Для наложения дополнительных областей задайте число пересечений с целью. По умолчанию учитывается центральное попадание.")
	}
}

var attackOps = map[string]supportOp{
	"warcry_bypass_cooldown_spending_X_rage_instead_of_endurance_charge":                     together(flat("CryRageCost"), fixed("UsesRage", 1)),
	"chance_for_exerted_attacks_to_not_reduce_count_%":                                       flat("SaveExertion"),
	"all_exposure_on_hit_for_duration_ms":                                                    flat("ExposureAllMS"),
	"inflict_impale_X_times_on_hit":                                                          flat("SupportImpales"),
	"support_spell_cascade_area_of_effect_+%_final":                                          more("SkillArea"),
	"support_spell_cascade_area_of_effect_+%_for_cascade":                                    cascadeArea("SpellCascadeAreaPct"),
	"support_spell_cascade_damage_+%_final":                                                  more("Damage"),
	"support_spell_cascade_number_of_cascades_per_side":                                      flat("CascadeSides"),
	"aftershock_area_of_effect_+%_final_from_support_dual_cascade_aftershocks":               cascadeArea("AftershockAreaPct"),
	"aftershock_damage_+%_final_from_support_dual_cascade_aftershocks":                       flat("CascadeDamage"),
	"number_of_dual_cascade_aftershocks":                                                     flat("CascadeSides"),
	"support_dual_cascade_aftershocks_attack_speed_+%_final":                                 more("Speed.attack"),
	"skill_consume_power_charge_to_gain_critical_strike_chance_+%_final":                     flat("PowerCrit"),
	"skill_cannot_generate_power_charges":                                                    flat("NoPower"),
	"skill_consume_frenzy_charge_to_gain_skill_speed_+%_final":                               flat("FrenzySpeed"),
	"skill_cannot_generate_frenzy_charges":                                                   flat("NoFrenzy"),
	"support_relentless_rage_gain_X_rage_on_skill_use_if_enough_was_spent":                   flat("RageAfterSpending"),
	"support_relentless_rage_spending_X_rage_grants_rage_on_next_skill_use":                  together(flat("RageThreshold"), fixed("UsesRage", 1)),
	"support_charged_shots_%_damage_to_gain_as_lightning":                                    flat("ChargedLightning"),
	"support_charged_shots_applies_every_X_shots":                                            flat("ChargedShotPeriod"),
	"support_charged_shots_recover_%_mana_cost_on_use":                                       flat("ChargedMana"),
	"support_withered_base_duration_ms":                                                      flat("WitherTouchMS"),
	"withered_on_hit_chance_%_for_every_100%_target_ailment_threshold_dealt_as_chaos_damage": flat("WitherTouchChance"),
	"wither_on_hit_chance_rollovercapped":                                                    flat("WitherRollover"),
}
