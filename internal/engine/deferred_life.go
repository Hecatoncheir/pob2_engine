package engine

import "math"

// Защитная серия состоит из одинаковых попаданий. Адаптация
// усиливается только со следующего удара, максимум трижды.
func (p *defenceSeries) adaptedHit(s map[string]float64) float64 {
	hit := s["EstimatedHitTaken"]
	if s["AdaptationLimit"] == 0 {
		return hit
	}
	best := 0.
	for _, key := range []string{"Fire", "Cold", "Lightning"} {
		best = max(best, s["Estimated"+key+"HitTaken"])
	}
	if best == 0 {
		return hit
	}
	if duration := s["AdaptationSeconds"]; duration > 0 {
		for len(p.adaptedAt) > 0 && p.adaptedAt[0]+duration <= p.at {
			p.adaptedAt = p.adaptedAt[1:]
		}
		p.adaptation = min(float64(len(p.adaptedAt)), s["AdaptationLimit"])
		p.adaptedAt = append(p.adaptedAt, p.at)
	}
	saved := best * min(1, p.adaptation*s["AdaptationReduction"]/100)
	p.adaptation = min(s["AdaptationLimit"], p.adaptation+1)
	s["Adaptations"] = p.adaptation
	s["PreventedByAdaptation"] += saved * s["DefenceRollFactor"]
	return hit - saved
}

func (p *defenceSeries) redirectTotem(hit float64, s map[string]float64) float64 {
	if p.totem <= 0 || s["TotemIntercept"] == 0 {
		return hit
	}
	part := min(p.totem, hit*s["TotemIntercept"]/100)
	s["TotemIntercepted"] += part
	p.totem -= part
	return hit - part
}

type lifeDebt struct{ until, rate float64 }

func (p *defenceSeries) deferLife(amount float64, s map[string]float64) float64 {
	duration := s["DeferredLifeSeconds"]
	if amount <= 0 || duration <= 0 {
		return amount
	}
	debt := amount * s["DeferredLifePct"] / 100
	p.deferred = append(p.deferred, lifeDebt{p.at + duration, debt / duration})
	s["LifeDeferred"] += debt
	return amount - debt
}

func (p *defenceSeries) payDebt(at float64, s map[string]float64) {
	if len(p.deferred) == 0 {
		return
	}
	remaining := p.deferred[:0]
	for _, debt := range p.deferred {
		amount := math.Max(0, min(at, debt.until)-p.at) * debt.rate
		p.life = max(0, p.life-amount)
		s["DeferredLifeLost"] += amount
		if at < debt.until {
			remaining = append(remaining, debt)
		}
	}
	p.deferred = remaining
}

// Отложенная потеря списывается однократно, даже между двумя ударами.
type delayedDamage struct{ at, amount float64 }

func (p *defenceSeries) payPhased(amount float64, s map[string]float64) {
	s["PhasedDamagePaid"] += amount
	shield := min(p.shield, amount*(1-s["ShieldBypassPct"]/100))
	p.shield -= shield
	amount -= shield
	mana := min(p.mana, amount*s["ManaBeforeLifePct"]/100)
	p.mana -= mana
	p.life = max(0, p.life-(amount-mana))
	p.recharge = p.at + s["EnergyShieldRechargeDelay"]
	if p.at >= p.uninterrupted {
		p.shieldStart = p.recharge
	}
}
