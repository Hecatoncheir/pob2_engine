package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

type useEffects struct {
	slam                                 *runicSlam
	waveStuns                            remainder
	thornOnChannel, channelReturns       native.HitParts
	burn                                 burnEffects
	forge                                forgingStrike
	cry                                  cryEffects
	power                                powerSource
	combat                               combatUse
	ancestral                            bool
	dazzle                               bool
	dazesConsumed, extraHits             float64
	volleyChains, volleyUses, cullDashes float64
	procs                                hitProcs
	parryHits                            remainder
	parriesConsumed                      float64
	supportSequence
	more, spent, charged, denied, combo, ignored, blocks, areaPeak float64
	spared, landed                                                 remainder
}

func (u *useEffects) report(s map[string]float64, prefix string) {
	u.combat.decay(s["RotationSeconds"])
	u.combat.report(s, prefix)
	if u.dazesConsumed > 0 {
		s[prefix+"DazesConsumed"] = u.dazesConsumed
		s[prefix+"GuaranteedExtraHits"] = u.extraHits
	}
	if u.parriesConsumed > 0 {
		s[prefix+"ParriesConsumed"] = u.parriesConsumed
	}
	if u.culled {
		s[prefix+"Culls"] = 1
	}
	for k, v := range map[string]float64{
		"ChargedVolleys": u.volleyUses, "VolleyChains": u.volleyChains, "CullDashes": u.cullDashes, "ArcaneSurges": u.surges, "ChargedShots": u.chargedShots, "ChargedLightning": u.extraLightning,
		"CascadeAreas": u.extraAreas, "CascadeOverlaps": u.overlaps,
		"ESLost": u.shieldLoss, "FreezeConsumed": u.freezeConsumed, "CullLife": u.cullLife, "CullMana": u.cullMana, "RallyLife": u.rally, "AdditionalCombo": u.extra, "EnragedUses": u.charged, "RageSpent": u.spent, "BlockedUses": u.denied, "ComboSpent": u.combo, "BlocksSpent": u.blocks, "ComboPeakAreaPct": u.areaPeak} {
		if v > 0 {
			s[prefix+k] = v
		}
	}
}

func (f *fight) availableCombo(g *damageGroup) float64 {
	if g.bell != nil {
		return math.Floor(g.bell.combo)
	}
	return max(0, math.Floor(g.bonus("InitialCombo")+f.meleeHits+g.support.extra-g.support.ignored))
}

func (f *fight) supportReady(g *damageGroup) bool {
	if !f.frenzyReady(g) {
		return false
	}
	stationary := g.bonus("StationaryMinMS") > 1000*f.stationaryTime(g)+timeEpsilon
	if f.blockedBySupport(g) || stationary || g.bonus("MissingTravel") > 0 || g.bonus("FinisherNeed") > f.availableCombo(g) || g.bonus("AncestralBlockCost") > g.bonus("SupportBlocks")-g.support.blocks {
		g.support.denied++
		f.record(g, "skip", 0, 0)
		return false
	}
	return true
}

func (f *fight) useSupport(g *damageGroup) {
	u := &g.support
	f.chargeSupports(g)
	f.useCombatSupport(g)
	f.powerUse(g)
	f.forgeUse(g)
	g.prepareChargedShot(f)
	f.losePools(g)
	f.rally(g)
	factor := f.comboFactor(g) * f.consumeRage(g) * f.stationaryFactor(g)
	if n := f.warcryRage(g); n > 0 {
		f.rage.restore(n)
	}
	if g.bonus("AncestralBlockCost") > 0 {
		u.blocks = g.bonus("SupportBlocks")
	}
	if clientmeta.HasTag(g.id, "Travel") {
		f.lastMovement = f.now
	}
	if rate := g.bonus("StoicismRate"); rate > 0 {
		elapsed := f.now - f.lastMovement
		if f.lastMovement < 0 {
			elapsed = f.now
			elapsed += g.bonus("StoicismStart")
		}
		factor *= 1 + min(30, math.Floor(elapsed)*rate)/100
	}
	u.more = 100 * (factor - 1)
	if n := g.bonus("UseRefundPct"); n > 0 {
		f.mana.restore(g.damage.Stats["ManaCost"] * n / 100)
		if g.bonus("LockLife") == 0 {
			f.life.restore(g.damage.Stats["LifeCost"] * n / 100)
		}
	}
}

func (f *fight) comboFactor(g *damageGroup) float64 {
	limit, need := g.bonus("ComboLimit"), g.bonus("FinisherNeed")
	if g.bell != nil {
		need = g.bell.spend(f.now)
	}
	if limit+need == 0 {
		return 1
	}
	stacks := need
	if g.bell == nil {
		stacks = min(max(need, limit), f.availableCombo(g))
	}
	g.support.ignored = f.meleeHits + g.support.extra + g.bonus("InitialCombo")
	f.charges.grant(f.now, g, power, g.support.comboPower.take(stacks*g.bonus("ComboToPower")/100))
	g.support.combo += stacks
	g.support.areaPeak = max(g.support.areaPeak, stacks*g.bonus("ComboArea"))
	return 1 + (g.bonus("FinisherDamage")+g.bonus("ComboDamage")*stacks)/100
}

func (f *fight) consumeRage(g *damageGroup) float64 {
	cost := g.bonus("EnrageCost")
	if cost <= 0 || f.rage.current+timeEpsilon < cost {
		return 1
	}
	u := &g.support
	if u.spared.take(g.bonus("SaveRagePct")/100) == 0 {
		f.rage.spend(cost)
		u.spent += cost
	}
	u.charged++
	return 1 + g.bonus("EnrageMore")/100
}

func (f *fight) retort(g *damageGroup, hits float64) {
	if f.parriedChance <= 0 {
		return
	}
	n := g.bonus("RetortFrenzy")
	if n <= 0 || g.support.parryHits.take(hits) == 0 {
		return
	}
	f.consumedParry(g, f.parriedChance)
	g.support.parriesConsumed += f.parriedChance
	f.charges.grant(f.now, g, frenzy, n*f.parriedChance)
	f.parriedChance = 0
}

func (f *fight) supportHit(g *damageGroup) {
	f.gambleshot(g)
	hits := g.damage.ExpectedHits()
	f.combatHit(g, hits)
	f.powerHit(g, hits)
	f.darkContact(g, hits)
	if clientmeta.HasTag(g.id, "Melee") && clientmeta.HasTag(g.id, "Strike") {
		landed := g.support.landed.take(hits)
		f.meleeHits += landed
		f.gainMantra(landed)
		g.support.extra += g.support.extraCombo.take(landed * g.bonus("ExtraCombo") / 100)
		g.support.ignored += landed
	}
	if n := g.bonus("BleedingRage"); n > 0 {
		f.rage.restore(n * hits)
	}

}

func expectedRepeats(n float64) supportOp {
	return func(a supportAction, v float64) { flat("TremorExpectedPct")(a, v*n) }
}

func expectedRoll(high bool, op supportOp) supportOp {
	return func(a supportAction, v float64) {
		weight := configured(a.m, "flukeHighPct", 50) / 100
		if !high {
			weight = 1 - weight
		}
		op(a, v*weight)
	}
}

func flukeDamage(a supportAction, v float64) {
	assumption(a.r, a.source, "Случайные исходы оценены по средним урону и возврату затрат. По умолчанию использованы равные вероятности.")
	expectedRoll(true, flat("FlukeDamage"))(a, v)
}

func chargeWindow(key string) supportOp {
	return func(a supportAction, v float64) {
		flat(key)(a, v)
		flat("InitialCombo")(a, math.Floor(a.input("baseCombo")))
	}
}
func blockedBlows(a supportAction, v float64) {
	flat("AncestralBlockCost")(a, v)
	flat("SupportBlocks")(a, a.input("supportBlocks"))
}

func startStoicism(a supportAction, _ float64) {
	flat("StoicismStart")(a, a.input("stoicismSeconds"))
	assumption(a.r, a.source, "Накопление урона отсчитывается с начала боя или заданного времени. Умения перемещения сбрасывают накопление.")
}

var rotationOps = map[string]supportOp{
	"support_rageforged_consumes_X_rage_to_enrage_skill_use": together(flat("EnrageCost"), fixed("UsesRage", 1)),
	"support_rageforged_enraged_damage_+%_final":             flat("EnrageMore"),
	"rage_skip_consume_chance_%":                             flat("SaveRagePct"),
	"gain_x_rage_on_hit_bleeding_enemy":                      when("enemyBleeding", together(flat("BleedingRage"), fixed("UsesRage", 1))),
	"warcry_grant_X_rage_per_5_power": func(a supportAction, v float64) {
		flat("WarcryRage")(a, math.Floor(a.input("warcryPower")/5)*v)
		flat("RagePerFivePower")(a, v)
		fixed("UsesRage", 1)(a, v)
	},
	"support_slam_chance_for_one_additional_aftershock_%":    expectedRepeats(1),
	"support_slam_chance_for_two_additional_aftershocks_%":   expectedRepeats(2),
	"support_slam_chance_for_three_additional_aftershocks_%": expectedRepeats(3),
	"support_unstable_earth_damage_+%_final":                 more("Damage"),
	"support_no_fear_damage_+%_final_per_second_up_to_30%":   flat("StoicismRate"),
	"skill_using_no_fear":                                    startStoicism,
	"support_randomise_higher_damage_+%_final":               flukeDamage,
	"support_randomise_lower_damage_+%_final":                expectedRoll(false, flat("FlukeDamage")),
	"support_randomise_higher_recover_%_cost_on_use":         expectedRoll(true, flat("UseRefundPct")),
	"support_randomise_lower_recover_%_cost_on_use":          expectedRoll(false, flat("UseRefundPct")),
	"support_randomise_higher_aoe_+%_final":                  expectedRoll(true, flat("FlukeArea")),
	"support_randomise_lower_aoe_+%_final":                   expectedRoll(false, flat("FlukeArea")),
	"support_randomise_higher_projectile_speed_+%_final":     expectedRoll(true, flat("FlukeSpeed")),
	"support_randomise_lower_projectile_speed_+%_final":      expectedRoll(false, flat("FlukeSpeed")),
}
