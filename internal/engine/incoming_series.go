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
	phased                                                []delayedDamage
	deferred                                              []lifeDebt
	adaptation                                            float64
	totem                                                 float64
	stock                                                 int
	shadeUntil                                            float64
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
	p.ward = min(s["MaxRunicWard"], p.ward+elapsed*s["RunicWardRegen"])
	p.restoreRecoup(s, at)
	p.life = min(s["LifeUnreserved"], p.life+elapsed*s["LifeRegenPerSecond"])
	p.mana = max(0, min(s["ManaUnreserved"], p.mana+elapsed*(s["ManaRegenPerSecond"]-s["ManaLossPerSecond"])))
	charge := max(0, at-max(p.recharge, p.at))
	p.shield = min(s["EnergyShield"], p.shield+charge*s["EnergyShieldRechargePerSecond"])
	p.payDebt(at, s)
	p.at = at
}

func (p *defenceSeries) take(s map[string]float64) {
	hit := p.adaptedHit(s) * s["DefenceRollFactor"]
	if next := s["StyleFirstDeflect"] + s["StyleDeflections"]*s["StyleDeflectPeriod"]; next > 0 && p.at+timeEpsilon >= next {
		hit *= 1 - s["DeflectedDamagePrevented"]/100
		s["StyleDeflections"]++
	}
	hit = p.shareWithShade(s, hit)
	hit = p.redirectTotem(hit, s)
	if hit <= 0 {
		return
	}
	if delayed := s["PhasedDamage"]; delayed > 0 && s["PhasedDelay"] > 0 {
		p.phased = append(p.phased, delayedDamage{p.at + s["PhasedDelay"], delayed * hit / s["EstimatedHitTaken"]})
	}
	p.recoupHit(s, hit)
	cost := 1 + (clientmeta.Defence().ChaosShieldCost-1)*s["EstimatedChaosHitTaken"]/hit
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
	p.loseLife(p.deferLife(hit-mana, s))
	p.createDecoy(s)
	p.recharge = p.at + s["EnergyShieldRechargeDelay"]
}

func defenceWindow(m build.Model, r *calculation.Result) {
	s := r.Stats
	interval := configured(m, "incomingInterval", 0)
	seconds := configured(m, "rotationSeconds", 10)
	_, known := s["EstimatedHitTaken"]
	if !known || interval < 0.1 || interval > 120 || seconds < 1 || seconds > 120 || s["LifeUnreserved"] <= 0 || s["StormTrials"] > 0 {
		return
	}
	if s["ReferencePhysicalHit"] > 0 {
		missing(r, "physicalHit", "Для серии входящих попаданий задайте урон хотя бы одного типа.")
		return
	}
	p := initialDefenceSeries(m, s)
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
	}
	return p
}
