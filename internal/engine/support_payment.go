package engine

import (
	"math"
)

type supportSequence struct {
	surgeMana, surges                                                                          float64
	shot                                                                                       bool
	impaleHits                                                                                 remainder
	faster, critMore, extraLightning, chargedShots, extraAreas, overlaps, critWeight, critUses float64
	culled                                                                                     bool
	comboPower, extraCombo, perfectCharges                                                     remainder
	extra, freezeConsumed, cullLife, cullMana, shieldLoss, rally, grudgeSpent                  float64
}

func (f *fight) cullingHit(g *damageGroup) {
	s := g.damage.Stats
	if f.culled || s["SupportCullLifePct"] <= 0 || s["SupportCullLifePct"] > s["CullThresholdPct"] || g.damage.ExpectedHits() <= 0 {
		return
	}
	f.culled = true
	f.abyssalReward(g)
	f.thrill(g)
	f.cullDashes(g)
	if chance, ok := s["SiphonExtraChargeChance"]; ok {
		f.charges.grant(f.now, g, power, 1+g.skillProcs.take(chance/100))
	}
	u := &g.support
	u.culled = true
	mana, life := f.mana.current, f.life.current
	f.mana.restore(s["Mana"] * g.bonus("RecoverManaCull") / 100)
	if g.bonus("LockLife") == 0 {
		f.life.restore(s["Life"] * g.bonus("RecoverLifeCull") / 100)
	}
	u.cullMana, u.cullLife = f.mana.current-mana, f.life.current-life
}

func (f *fight) rally(g *damageGroup) {
	pct := g.bonus("RallyHeal")
	if pct == 0 || f.charges.pools[endurance].current == 0 {
		return
	}
	n := f.charges.consume(g, endurance, f.charges.pools[endurance].current)
	if g.bonus("LockLife") > 0 {
		return
	}
	before := f.life.current
	f.life.restore(n * g.damage.Stats["Life"] * pct / 100)
	g.support.rally += f.life.current - before
}

func (f *fight) losePools(g *damageGroup) {
	fraction := g.bonus("PoolLoss") / 100
	if fraction <= 0 {
		return
	}
	// Потеря зависит от текущего остатка после оплаты. Её нельзя вернуть
	// как затраты на умение, и она не считается входящим попаданием.
	lost := math.Floor(f.mana.current * fraction)
	f.mana.current -= lost
	f.mana.lost += lost
	lost = math.Floor((f.life.current + 1) * fraction)
	f.life.current -= lost
	f.life.lost += lost
	if f.defence != nil {
		lost = math.Floor(f.defence.series.shield * fraction)
		f.defence.series.shield -= lost
	} else {
		lost = math.Floor(max(0, g.damage.Stats["EnergyShield"]-f.poolShieldLoss) * fraction)
	}
	f.poolShieldLoss += lost
	g.support.shieldLoss += lost
}

func (f *fight) stationaryTime(g *damageGroup) float64 {
	if f.lastMovement < 0 {
		return f.now + g.bonus("StationaryBefore")
	}
	return f.now - f.lastMovement
}

func (f *fight) stationaryFactor(g *damageGroup) float64 {
	if g.bonus("StationaryMinMS") == 0 {
		return 1
	}
	pct := math.Floor(f.stationaryTime(g)*4+timeEpsilon) * g.bonus("StationaryDamage")
	return 1 + min(pct, g.bonus("StationaryMax"))/100
}

func (f *fight) consumeFreezeForDamage(g *damageGroup) float64 {
	pct := g.bonus("ConsumeFreeze")
	if pct <= 0 || g.damage.ExpectedHits() <= 0 {
		return 1
	}
	if f.frost.until > f.now {
		f.consumeFreeze()
	} else if g.bonus("FrozenAtStart") > 0 && !f.usedInitialFreeze {
		f.usedInitialFreeze = true
	} else {
		return 1
	}
	g.support.freezeConsumed++
	if g.bonus("ChillAfterFreeze") > 0 {
		f.hazards.chilled = true
	}
	return 1 + pct/100
}

func (f *fight) directControl(g *damageGroup) {
	if g.damage.Stats["RendingDashHits"] == 0 {
		f.cullingHit(g)
	}
	f.tryDaze(g)
	if v := g.damage.Stats["ElectrocuteMultiplier"]; g.link == nil && (v > 0 || f.conductiveTarget() || g.bonus("CanOverload") > 0) {
		f.electricHit(g, g.damage, v, 1+f.hazards.rareUses+int(g.bonus("ExtraElectrocuteUses")))
	}
	if n := g.bonus("PerfectEndurance"); n > 0 && g.timing == nil {
		f.charges.grant(f.now, g, endurance, g.support.perfectCharges.take(n*min(1, g.damage.ExpectedHits())/100))
	}
}

func freezeDamage(a supportAction, v float64) {
	flat("ConsumeFreeze")(a, v)
	when("enemyFrozen", fixed("FrozenAtStart", 1))(a, v)
}

func extraCombo(a supportAction, v float64) {
	flat("ExtraCombo")(a, v)
	flat("InitialCombo")(a, math.Floor(a.input("baseCombo")))
}

func positionGate(a supportAction, v float64) {
	flat("StationaryMinMS")(a, v)
	flat("StationaryBefore")(a, a.input("stoicismSeconds"))
}

func requireTravel(a supportAction, v float64) {
	a.r.Stats["RequiredTravelMetres"] = v / 10
	if a.input("actionTravel")*10 < v {
		fixed("MissingTravel", 1)(a, v)
	}
}

var paymentOps = map[string]supportOp{
	"consume_endurance_charges_on_use_to_recover_%_maximum_life_per_charge": flat("RallyHeal"),
	"skill_cannot_generate_endurance_charges":                               flat("NoEndurance"),
	"chance_%_to_gain_a_power_charge_per_combo_spent":                       flat("ComboToPower"),
	"additional_combo_gain_chance_%":                                        extraCombo,
	"lose_%_of_life_es_and_mana_when_skill_is_used":                         flat("PoolLoss"),
	"support_cooldown_reduction_cooldown_recovery_+%":                       inc("CooldownRecovery"),
	"skill_cannot_be_used_unless_stationary_for_X_ms":                       positionGate,
	"support_unmoving_damage_+%_final_per_250_ms_stationary":                flat("StationaryDamage"),
	"support_unmoving_damage_multiplier_cap":                                flat("StationaryMax"),
	"skill_unusable_until_moved_X_distance":                                 requireTravel,
	"support_mobile_assault_skill_speed_+%_final":                           more("Speed"),
	"support_active_skill_consume_enemy_freeze_to_gain_damage_+%_final":     freezeDamage,
	"never_freeze": metric("CannotFreeze"),
	"support_active_skill_consume_enemy_freeze_to_apply_chill":     flat("ChillAfterFreeze"),
	"chance_to_gain_endurance_charge_on_perfect_timing_hit_%":      when("perfectTiming", flat("PerfectEndurance")),
	"perfect_timing_window_ms_+%":                                  inc("PerfectWindow"),
	"support_window_of_opportunity_perfect_timing_damage_+%_final": when("perfectTiming", more("Damage")),
}
