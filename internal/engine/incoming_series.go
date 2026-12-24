package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

// Контрольный сценарий защиты без расхода на умения и без похищения.
// Потери от прошедшего попадания не уменьшаются на шанс блока повторно.
type defenceSeries struct {
	nextLowRecovery                                       float64
	armourGuard, armourGuardUntil                         float64
	meditating                                            bool
	pet                                                   *fightingPet
	loyalty, romira                                       float64
	hideGuard, hideUntil, lastTaken                       float64
	sorceryReady, wardAdvanced                            float64
	shieldStart                                           float64
	uninterrupted                                         float64
	shadowGuard, shadowEnd                                float64
	jade, jadeEnd                                         float64
	runeGuard, runeEnd, vaalEnd, vaalPct                  float64
	chainGuard, guardEnd                                  float64
	shared                                                bool
	reserved                                              []delayedDamage
	adaptedAt                                             []float64
	companion                                             float64
	phased                                                []delayedDamage
	deferred                                              []lifeDebt
	adaptation                                            float64
	totem                                                 float64
	stock                                                 int
	shadeUntil                                            float64
	sorcery                                               float64
	ward, intercepted, wardSpent, shadeLife, triggerReady float64
	recoup                                                []recoupWindow
	life, mana, shield                                    float64
	at, recharge                                          float64
}

func (p *defenceSeries) recover(at float64, s map[string]float64) {
	for len(p.phased) > 0 && p.phased[0].at <= at+1e-9 {
		v := p.phased[0]
		p.phased = p.phased[1:]
		p.restore(min(at, v.at), s)
		p.payPhased(v.amount, s)
		if p.life <= 0 {
			return
		}
	}
	p.restore(at, s)
}

func (p *defenceSeries) restore(at float64, s map[string]float64) {
	elapsed := at - p.at
	p.ward = refillWard(p.ward, s["MaxRunicWard"], max(0, at-max(p.at, p.wardAdvanced))*s["RunicWardRegen"])
	p.restoreRecoup(s, at)
	if !p.shared {
		life := p.life + elapsed*s["LifeRegenPerSecond"]
		if s["OverflowRegen"] > 0 {
			p.shield = min(s["EnergyShield"], p.shield+max(0, life-s["LifeUnreserved"]))
		}
		p.life = min(s["LifeUnreserved"], life)
		p.mana = max(0, min(s["ManaUnreserved"], p.mana+elapsed*(s["ManaRegenPerSecond"]-s["ManaLossPerSecond"])))
	}
	charge := max(0, at-max(p.recharge, p.at))
	p.life = min(s["LifeUnreserved"], p.life+charge*s["LifeRechargePerSecond"])
	shieldTime := max(0, at-max(p.shieldStart, p.at))
	if !p.meditating {
		p.shield = rechargeShield(p.shield, s["EnergyShield"], p.waterRecharge(s, at, shieldTime))
	}
	if p.shield >= s["EnergyShield"] {
		p.uninterrupted = 0
	}
	p.payDebt(at, s)
	p.applyDot(at, s)
	p.at = at
}

func (p *defenceSeries) applyDot(at float64, s map[string]float64) {
	end := min(at, s["IncomingDotSeconds"])
	if end <= p.at {
		return
	}
	first := max(0, min(end, 1)-p.at)
	lost := first*s["IncomingDotFirstRate"] + (end-p.at-first)*s["IncomingDotLaterRate"]
	blocked := min(p.shield, lost*(1-s["ShieldBypassPct"]/100))
	if lost > 0 {
		p.meditating = false
	}
	p.shield -= blocked
	p.life = max(0, p.life-lost+blocked)
	s["DefenceDotTaken"] += lost
}

func (p *defenceSeries) take(s map[string]float64) {
	p.lastTaken = 0
	hit := p.adaptedHit(s) * s["DefenceRollFactor"]
	hit *= 1 - intimidateReduction(s, p.at)/100
	hit = p.adjustIncoming(hit, s)
	hit = p.redirectIncoming(hit, s)
	hit = p.guardHit(hit, s)
	hit = p.waterBubble(hit, s)
	hit = p.standardGuard(hit, s)
	hit = p.reserveNightguard(hit, s)
	if hit <= 0 {
		return
	}
	if delayed := s["PhasedDamage"]; delayed > 0 && s["PhasedDelay"] > 0 {
		p.phased = append(p.phased, delayedDamage{p.at + s["PhasedDelay"], delayed * hit / s["EstimatedHitTaken"]})
	}
	p.lastTaken = hit
	p.oasisRecovery(s, hit)
	p.recoupHit(s, hit)
	p.spendHit(hit, s["EstimatedChaosHitTaken"], s)
}

func (p *defenceSeries) spendHit(hit, chaos float64, s map[string]float64) {
	if hit <= 0 {
		return
	}
	p.meditating = false
	cost := 1 + (clientmeta.Defence().ChaosShieldCost-1)*chaos/hit
	blocked := min(p.shield/cost, hit*(1-s["ShieldBypassPct"]/100))
	p.shield = max(0, p.shield-blocked*cost)
	hit -= blocked
	pct := s["ManaBeforeLifePct"]
	if s["HigherManaFirst"] > 0 {
		pct = s["NormalManaBeforeLifePct"]
		if p.mana > p.life {
			pct = 100
		}
	}
	mana := min(p.mana, hit*pct/100)
	p.mana -= mana
	if s["LockLife"] == 0 || p.shield <= 0 {
		before := p.life
		p.loseLife(p.deferLife(hit-mana, s))
		if s["AffinitySteps"] > 0 {
			p.affinityLowLife(before, s)
		}
	}
	p.createDecoy(s)
	p.recharge = p.at + s["EnergyShieldRechargeDelay"]
	if p.at >= p.uninterrupted {
		p.shieldStart = p.recharge
	}
}

func defenceWindow(m build.Model, r *calculation.Result) {
	s := r.Stats
	interval := enemyHitInterval(m, s)
	seconds := configured(m, "rotationSeconds", 10)
	_, known := s["EstimatedHitTaken"]
	if s["SharedDefence"] > 0 || !known || interval < 0.1 || interval > 120 || seconds < 1 || seconds > 120 || s["LifeUnreserved"] <= 0 || s["StormTrials"] > 0 {
		return
	}
	if s["ReferencePhysicalHit"] > 0 {
		missing(r, "physicalHit", "Для серии входящих попаданий задайте урон хотя бы одного типа.")
		return
	}
	p := initialDefenceSeries(m, s)
	p.sorcery = configured(m, "baseWard", s["SorceryWardMaximum"])
	p.companion = configured(m, "companionLife", 0)
	p.takeHits(s, interval, seconds)
	if s["MaxRunicWard"] > 0 {
		s["DefenceWardLeft"] = p.ward
		s["WardSpent"] = p.wardSpent
	}
	if s["ShadeLife"] > 0 || s["ScapegoatShadeLife"] > 0 {
		s["ShadeIntercepted"] = p.intercepted
		assumption(r, "defence.shades", "Для защитной серии учитывается ближайшая тень в начале боя и замены от «Козла отпущения». Тени от атак в эту отдельную серию не добавлены.")
	}
	if p.life <= 0 {
		s["DefenceDeathSeconds"] = p.at
	}
	s["DefenceShieldLeft"], s["DefenceLifeLeft"], s["DefenceManaLeft"] = p.shield, p.life, p.mana
	assumption(r, "defence.series", "Серия прошедших ударов рассчитана отдельно от ротации. Учтены регенерация и перезарядка щита при начальных свойствах защиты. Затраты умений и похищение исключены.")
}

func (p *defenceSeries) takeHits(s map[string]float64, interval, seconds float64) {
	for i := 1; i <= int(math.Floor((seconds+1e-9)/interval)); i++ {
		p.recover(min(seconds, float64(i)*interval), s)
		if p.life <= 0 {
			s["DefenceDeathSeconds"] = p.at
			break
		}
		p.take(s)
		s["DefenceHits"] = float64(i)
		if p.life <= 0 {
			s["DefenceDeathSeconds"] = p.at
			break
		}
	}
	if p.life > 0 {
		p.recover(seconds, s)
	}
}

func initialDefenceSeries(m build.Model, s map[string]float64) defenceSeries {
	p := defenceSeries{
		life:   min(s["LifeUnreserved"], configured(m, "initialLife", s["LifeUnreserved"])),
		mana:   min(s["ManaUnreserved"], configured(m, "initialMana", s["ManaUnreserved"])),
		shield: min(s["EnergyShield"], configured(m, "initialShield", s["EnergyShield"])),
	}
	if m.Config["hasTotem"].Value == "true" {
		p.totem = configured(m, "initialTotemLife", 0)
	}
	p.stock = int(s["ScapegoatUses"])
	p.ward = s["MaxRunicWard"]
	if configured(m, "initialShades", 0) > 0 {
		p.setShade(s)
	}
	s["DefenceRollFactor"] = incomingRoll(configured(m, "incomingMinimumPct", 100), s["IncomingUnluckyPct"])
	if m.Config["hitRecently"].Value == "true" {
		p.recharge = s["EnergyShieldRechargeDelay"]
		p.shieldStart = p.recharge
	}
	return p
}

// Каждая порция резерва освобождается отдельно через пять секунд.
// При нехватке ресурса следующий удар проходит по обычным правилам.
func (p *defenceSeries) reserveNightguard(hit float64, s map[string]float64) float64 {
	available := s["MaximumNightguard"]
	if hit <= 0 || available == 0 {
		return hit
	}
	for len(p.reserved) > 0 && p.reserved[0].at <= p.at+timeEpsilon {
		p.reserved = p.reserved[1:]
	}
	for _, v := range p.reserved {
		available -= v.amount
	}
	if hit > available {
		return hit
	}
	p.reserved = append(p.reserved, delayedDamage{p.at + 5, hit})
	s["NightguardPrevented"] += hit
	return 0
}

func (p *defenceSeries) guardHit(hit float64, s map[string]float64) float64 {
	hit = p.armourGuardHit(hit, s)
	if p.hideGuard > 0 && p.at < p.hideUntil {
		n := min(hit, p.hideGuard)
		hit -= n
		p.hideGuard -= n
		s["ComposureAbsorbed"] += n
	}
	if p.jade > 0 && p.at < p.jadeEnd {
		n := min(hit, p.jade)
		hit -= n
		p.jade -= n
		s["JadeAbsorbed"] += n
	}
	if p.shadowGuard > 0 && p.at < p.shadowEnd {
		blocked := min(hit, p.shadowGuard)
		hit -= blocked
		p.shadowGuard -= blocked
		s["DarknessGuardAbsorbed"] += blocked
	}
	if p.chainGuard > 0 && p.at < p.guardEnd {
		blocked := min(p.chainGuard, hit)
		hit -= blocked
		p.chainGuard -= blocked
		s["ChainGuardAbsorbed"] += blocked
	}
	return hit
}

func (p *defenceSeries) adjustIncoming(hit float64, s map[string]float64) float64 {
	if hit > 0 && p.life > 0 && s["LifeBeforeHitPct"] > 0 {
		missing := max(0, s["LifeUnreserved"]-p.life)
		p.life += missing * min(100, s["LifeBeforeHitPct"]) / 100
	}
	if s["DebilitateSeconds"] > 0 && p.at > 0 && s["RotationSeconds"] > 0 {
		step := s["RotationSeconds"] / s["DebilitateSeconds"]
		if math.Mod(p.at, step) < 1 {
			hit *= .9
		}
	}
	if pct := s["EnemyCriticalChance"]; pct > 0 {
		hit *= 1 + pct*s["SeriesEnemyCritBonus"]/10000
	}
	if next := s["StyleFirstDeflect"] + s["StyleDeflections"]*s["StyleDeflectPeriod"]; next > 0 && p.at+timeEpsilon >= next {
		hit *= 1 - s["DeflectedDamagePrevented"]/100
		s["StyleDeflections"]++
	}
	return hit
}

func (p *defenceSeries) redirectIncoming(hit float64, s map[string]float64) float64 {
	hit = p.absorbSpellWard(hit, s)
	hit = p.shareWithShade(s, hit)
	hit = p.redirectTotem(hit, s)
	return p.shareWithCompanion(hit, s)
}
