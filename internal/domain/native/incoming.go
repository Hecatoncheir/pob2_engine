package native

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
	"maps"
)

// Все составляющие относятся к одному попаданию. Если удар не задан,
// используем явный контрольный сценарий для сравнения сборок.
const referenceHit = 1000
const (
	physical = iota
	fire
	cold
	lightning
	chaos
)

var hitTypes = [5]string{"Physical", "Fire", "Cold", "Lightning", "Chaos"}

type incoming [5]float64

func (h incoming) total() float64 { return h[physical] + h[fire] + h[cold] + h[lightning] + h[chaos] }

func (e Encounter) damage(s map[string]float64, mods modifier.List) {
	h := incoming{e.PhysicalHit, e.FireHit, e.ColdHit, e.LightningHit, e.ChaosHit}
	if h.total() == 0 {
		h[physical] = referenceHit
		s["ReferencePhysicalHit"] = referenceHit
	}
	s["IncomingHit"] = h.total()
	for i, element := range hitTypes {
		s["Incoming"+element+"Hit"] = h[i]
	}
	shifted := h.convert(mods)
	if mods.Resolve("ChaosImmune", nil).Known {
		shifted[chaos] = 0
		s["ChaosImmune"] = 1
		s["EstimatedChaosHitTaken"] = 0
	}
	taken, ok := shifted.expectedHit(s, mods)
	if !ok {
		return
	}
	s["EstimatedHitTaken"] = taken.total()
	// Повторная потеря не является ещё одним попаданием и не запускает
	// пассивные эффекты. Восстанавливаем базу до уменьшения на 30%.
	if pct := mods.Resolve("PhasedPct", nil).Base; pct > 0 && pct < 100 {
		s["PhasedDamage"] = taken.total() * pct / (100 - pct)
	}
	s["EstimatedBlockedHitTaken"] = taken.total() * s["BlockedDamagePct"] / 100
	s["EstimatedAverageHitTaken"] = taken.total() * expectedFraction(s)
	if taken.total() == 0 || s["EstimatedAverageHitTaken"] == 0 {
		s["NoExpectedHitDamage"] = 1
	}
	taken.resources(s, mods)
}

// Перенос выполняется один раз по исходным долям. Уже перенаправленный
// урон не участвует в следующей замене типа.
func (h incoming) convert(mods modifier.List) incoming {
	out := h
	for _, i := range []int{physical, fire, cold, lightning, chaos} {
		var shares incoming
		for _, j := range []int{fire, cold, lightning, chaos} {
			shares[j] = mods.Resolve(hitTypes[i]+"As"+hitTypes[j], nil).Base
		}
		denominator := max(100, shares.total())
		for j, pct := range shares {
			moved := h[i] * pct / denominator
			out[i] -= moved
			out[j] += moved
		}
	}
	return out
}

// Сердце серафима меняет сопротивления на одно попадание целиком.
// Броня и порог уменьшения урона нелинейны, поэтому усредняем два исхода.
func (h incoming) expectedHit(s map[string]float64, mods modifier.List) (incoming, bool) {
	chance := percent(s["SeraphsHeartChancePct"]) / 100
	if chance == 0 {
		return h.mitigate(s, mods)
	}
	other := maps.Clone(s)
	for _, name := range hitTypes[1:] {
		other[name+"Resist"] = 90
	}
	protected, _ := h.mitigate(other, mods)
	normal, ok := h.mitigate(s, mods)
	if !ok {
		return incoming{}, false
	}
	for i, name := range hitTypes {
		if h[i] == 0 {
			continue
		}
		normal[i] += chance * (protected[i] - normal[i])
		s["Estimated"+name+"HitTaken"] = normal[i]
		key := "Estimated" + name + "Reduction"
		s[key] += chance * (other[key] - s[key])
	}
	s["SeraphsHeartProtectedHit"] = protected.total()
	return normal, true
}

func mitigationInputs(i int, hit float64, s map[string]float64, mods modifier.List) (float64, float64, bool) {
	if i != physical {
		name := hitTypes[i]
		resist, known := s[name+"Resist"]
		return hit * (1 - resist/100), s[name+"Armour"], known
	}
	armour := s["DefendingArmour"]
	if mods.Resolve("CombineEvasion", nil).Known {
		armour += s["Evasion"]
	}
	armour += mods.Resolve("ShieldForArmour", nil).Base * s["CurrentShieldForArmour"] / 100
	return hit, armour, true
}

// SelfPhysicalHit учитывает защиту от собственного физического удара.
// Уклонение и блок относятся только к внешнему источнику.
func SelfPhysicalHit(raw float64, s map[string]float64, mods modifier.List) float64 {
	snapshot := maps.Clone(s)
	taken, _ := (incoming{physical: raw}).mitigate(snapshot, mods)
	return taken[physical]
}

func expectedReduction(armour, hit, limit float64, mods modifier.List) float64 {
	reduction := physicalReduction(armour, hit, limit)
	if p := percent(mods.Resolve("DoubleArmourChance", nil).Base) / 100; p > 0 {
		reduction += p * (physicalReduction(2*armour, hit, limit) - reduction)
	}
	return reduction
}

func (h incoming) mitigate(s map[string]float64, mods modifier.List) (incoming, bool) {
	beforeTaken := 0.0
	var taken incoming
	for i, name := range hitTypes {
		if h[i] <= 0 {
			continue
		}
		after, armour, ok := mitigationInputs(i, h[i], s, mods)
		if !ok {
			return incoming{}, false
		}
		reduction := expectedReduction(armour, after, s["PhysicalReductionMax"], mods)
		beforeTaken += rules.Number("mitigated_hit", after, reduction, 1)
		scope := modifier.Scope{"elemental": i != physical && i != chaos}
		taken[i] = rules.Number("mitigated_hit", after, reduction, mods.Resolve("DamageTaken", scope).Apply(1, modifier.Exact))
		taken[i] = max(0, taken[i]+mods.Resolve(name+"FlatTaken", nil).Base)
		recordPrevention(i, h[i], taken[i], s, mods)
		s["Estimated"+name+"Reduction"] = reduction
		s["Estimated"+name+"HitTaken"] = taken[i]
	}
	taken.reduceMountainHit(s, mods, beforeTaken)
	return taken, true
}

func (taken *incoming) reduceMountainHit(s map[string]float64, mods modifier.List, beforeTaken float64) {
	if limit := mods.Resolve("MountainHitLimit", nil).Base; limit > 0 && beforeTaken <= s["Life"]*limit/100 {
		for i, name := range hitTypes {
			if taken[i] > 0 {
				taken[i] *= .6
				s["Estimated"+name+"HitTaken"] = taken[i]
			}
		}
		s["MountainHitReductionPct"] = 40
	}
}

func expectedFraction(s map[string]float64) float64 {
	return rules.Number("incoming_fraction", s["EvadeChance"], s["BlockChanceForHit"], s["BlockedDamagePct"], s["EstimatedDeflectChance"], s["DeflectedDamagePrevented"])
}

type protectionPools struct {
	life, mana, shield               float64
	bypass, manaFraction, shieldCost float64
}

func (h incoming) resources(s map[string]float64, mods modifier.List) {
	life, known := s["LifeUnreserved"]
	if !known || s["LifeReservationDeficit"] > 0 || s["ManaReservationDeficit"] > 0 {
		return
	}
	p := protectionPools{life: life, mana: s["ManaUnreserved"], shield: s["EnergyShield"], shieldCost: 1}
	p.bypass = percent(mods.Resolve("ShieldBypass", nil).Base) / 100
	if h.total() > 0 {
		p.shieldCost += (clientmeta.Defence().ChaosShieldCost - 1) * h[chaos] / h.total()
		p.manaFraction = h.manaShare(mods)
	}
	if mods.Resolve("HigherManaFirst", nil).Known {
		s["NormalManaBeforeLifePct"] = p.manaFraction * 100
		if p.mana > p.life {
			p.manaFraction = 1
		}
	}
	s["ShieldBypassPct"] = p.bypass * 100
	s["ManaBeforeLifePct"] = p.manaFraction * 100
	p.losses(h.total(), s)
	if expected := s["EstimatedAverageHitTaken"]; expected > 0 {
		s["EffectiveHitPool"] = rules.Number("effective_pool", p.capacity(), s["IncomingHit"], expected)
	}
}

func (h incoming) manaShare(mods modifier.List) float64 {
	base := percent(mods.Resolve("ManaBeforeLife", nil).Base)
	elemental := percent(mods.Resolve("ManaBeforeLife", modifier.Scope{"elemental": true}).Base)
	fraction := (h[fire] + h[cold] + h[lightning]) / h.total()
	return (base + (elemental-base)*fraction) / 100
}

// Потери от одного прошедшего удара при полных доступных ресурсах.
// Нехватка щита или маны переносит остаток на следующий ресурс.
func (p protectionPools) losses(taken float64, s map[string]float64) {
	absorbed := min(p.shield/p.shieldCost, taken*(1-p.bypass))
	rest := taken - absorbed
	mana := min(p.mana, rest*p.manaFraction)
	s["EstimatedShieldLoss"] = absorbed * p.shieldCost
	s["EstimatedManaLoss"] = mana
	s["EstimatedLifeLoss"] = min(p.life, rest-mana)
	s["EstimatedOverkill"] = max(0, rest-mana-p.life)
}

// Запас до исчерпания здоровья ограничен долей урона мимо маны,
// затем долей урона мимо щита. Восстановление между ударами исключено.
func (p protectionPools) capacity() float64 {
	if p.life <= 0 {
		return 0
	}
	pool := p.life + p.mana
	if p.manaFraction < 1 {
		pool = min(pool, p.life/(1-p.manaFraction))
	}
	total := pool + p.shield/p.shieldCost
	if p.bypass > 0 {
		total = min(total, pool/p.bypass)
	}
	return total
}

func recordPrevention(i int, raw, loss float64, s map[string]float64, mods modifier.List) {
	if i == physical || i == fire {
		name := hitTypes[i]
		prevented := max(0, raw-loss)
		if pct := mods.Resolve("RecoupPrevented"+name, nil).Base; pct > 0 {
			s["LifeRecoupPer"+name+"Hit"] = prevented * pct / 100
		}
	}
}
