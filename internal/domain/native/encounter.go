package native

import (
	"fmt"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

// Encounter задаёт расчёт для одной цели. Указанный ноль отличается от
// отсутствующего параметра, например у противника без уклонения.
type Encounter struct {
	FireHit       float64    `json:"fireHit,omitempty"`
	ColdHit       float64    `json:"coldHit,omitempty"`
	LightningHit  float64    `json:"lightningHit,omitempty"`
	ChaosHit      float64    `json:"chaosHit,omitempty"`
	Conditions    Conditions `json:"conditions,omitempty"`
	EnemyLevel    int        `json:"enemyLevel,omitempty"`
	EnemyEvasion  *float64   `json:"enemyEvasion,omitempty"`
	EnemyAccuracy *float64   `json:"enemyAccuracy,omitempty"`
	Distance      float64    `json:"distance,omitempty"`
	PhysicalHit   float64    `json:"physicalHit,omitempty"`
	HitChance     *float64   `json:"hitChance,omitempty"`
	EvadeChance   *float64   `json:"evadeChance,omitempty"`
}

func (e Encounter) Validate() error {
	if e.EnemyLevel < 0 || e.EnemyLevel > 100 || !inRange(0, 1e9, e.Distance, e.PhysicalHit, e.FireHit, e.ColdHit, e.LightningHit, e.ChaosHit) {
		return fmt.Errorf("проверьте уровень противника, дистанцию и входящий физический удар")
	}
	for _, v := range []*float64{e.EnemyAccuracy, e.EnemyEvasion} {
		if v != nil && !inRange(0, 1e9, *v) {
			return fmt.Errorf("недопустимый рейтинг противника")
		}
	}
	for _, v := range []*float64{e.HitChance, e.EvadeChance} {
		if v != nil && !inRange(0, 100, *v) {
			return fmt.Errorf("вероятность должна быть от 0 до 100")
		}
	}
	return nil
}

// Рейтинги и пределы поступают из клиента. Форма кривых ниже — оценка
// планировщика. Коэффициенты не извлечены из формул игрового сервера.
func avoidance(rating, accuracy, cap float64) float64 {
	return rules.Number("avoidance", rating, accuracy, cap)
}
func physicalReduction(armour, hit, cap float64) float64 {
	return rules.Number("armour_reduction", armour, hit, cap)
}

func valueOr(v *float64, fallback float64) float64 {
	if v != nil {
		return *v
	}
	return fallback
}

func (e Encounter) distancePenalty() float64 {
	c := clientmeta.Combat()
	return rules.Number("distance_penalty", e.Distance, c.NearMetres, c.FarMetres, c.PenaltyPct)
}

func (e Encounter) AddConditions(mods *modifier.List) {
	if e.Conditions["blinded"] {
		for _, stat := range []string{"Accuracy", "Evasion"} {
			mods.Add(stat, modifier.More, -clientmeta.Combat().BlindPct, "config.blinded")
		}
	}
}

// Apply ожидает проверенные параметры и уже рассчитанные рейтинги персонажа.
func (e Encounter) Apply(level int, stats map[string]float64, mods modifier.List) {
	if e.EnemyLevel != 0 {
		level = e.EnemyLevel
	}
	c := clientmeta.Combat()
	level = max(1, min(level, len(c.Monsters)))
	base := c.Monsters[level-1]
	stats["EnemyLevel"] = float64(level)
	stats["EnemyEvasion"] = max(0, mods.Resolve("EnemyEvasion", nil).Apply(valueOr(e.EnemyEvasion, base[0]), modifier.Exact))
	stats["EnemyAccuracy"] = mods.Resolve("EnemyAccuracy", nil).Apply(valueOr(e.EnemyAccuracy, base[1]), modifier.Exact)
	if e.Conditions["enemyBlinded"] {
		blind := min(100, mods.Resolve("BlindEffect", nil).Apply(c.BlindPct, modifier.Exact))
		stats["EnemyEvasion"] *= 1 - blind/100
		stats["EnemyAccuracy"] *= 1 - blind/100
	}
	stats["Distance"] = e.Distance
	if mods.Resolve("EnemyDistancePenalty", nil).Known {
		stats["EnemyAccuracy"] *= 1 - e.distancePenalty()/100
	}
	e.protection(stats, mods)
	e.avoid(stats, mods)
	e.block(stats, mods)
	e.damage(stats, mods)
}

func (e Encounter) protection(s map[string]float64, mods modifier.List) {
	c := clientmeta.Combat()
	cap := mods.Resolve("PhysicalCap", nil)
	s["PhysicalReductionMax"] = c.PhysicalCap
	if cap.Known {
		s["PhysicalReductionMax"] = cap.Base
	}
	armour := s["Armour"]
	if defend := mods.Resolve("DefendArmourPct", nil); defend.Known {
		armour *= defend.Base / 100
	}
	if e.Distance > 6 {
		armour *= mods.Resolve("DistantArmour", nil).Apply(1, modifier.Exact)
	}
	if e.Conditions["incomingCritical"] {
		armour *= mods.Resolve("CriticalArmour", nil).Apply(1, modifier.Exact)
	}
	s["ChaosArmour"] = armour * mods.Resolve("ChaosArmour", nil).Base / 100
	s["DefendingArmour"] = armour
	general := mods.Resolve("ElementalArmour", nil).Base
	for _, element := range []string{"Fire", "Cold", "Lightning"} {
		key := element + "Armour"
		s[key] = (armour*(general+mods.Resolve(key, nil).Base) + s["Evasion"]*mods.Resolve("ElementalFromEvasion", nil).Base) / 100
	}

}

func (e Encounter) avoid(s map[string]float64, mods modifier.List) {
	c := clientmeta.Combat()
	cap := c.EvadeCap
	if limit := mods.Resolve("EvadeCap", nil); limit.Known {
		cap = limit.Base
	}
	s["EvadeChanceMax"] = cap
	evade := avoidance(s["Evasion"], s["EnemyAccuracy"], cap)
	if mods.Resolve("UnluckyEvade", nil).Known {
		evade = rules.Number("unlucky", evade)
	}
	deflect := e.deflection(s, mods)
	if e.Conditions["pinned"] || e.Conditions["heavyStunned"] {
		evade = 0
	}
	if e.Conditions["heavyStunned"] {
		deflect = 0
	}
	prevented := c.DeflectedPct + mods.Resolve("DeflectedPrevention", nil).Base
	if e.Conditions["incomingCritical"] {
		prevented += mods.Resolve("CriticalDeflectedPrevention", nil).Base
	}
	s["DeflectedDamagePrevented"] = percent(prevented)
	if e.Conditions["inStealth"] && mods.Resolve("KeepStealth", nil).Known {
		s["RetainStealthOnHitPct"] = deflect
	}
	s["EstimatedDeflectChance"] = deflect
	s["EvadeChance"] = valueOr(e.EvadeChance, evade)
	if e.EvadeChance == nil {
		s["EstimatedEvadeChance"] = evade
	}
}

func (e Encounter) deflection(s map[string]float64, mods modifier.List) float64 {
	base := (s["Evasion"]*mods.Resolve("DeflectionFromEvasion", nil).Base + s["Armour"]*mods.Resolve("DeflectionFromArmour", nil).Base) / 100
	s["Deflection"] = max(0, mods.Resolve("Deflection", nil).Apply(base, modifier.Floor))
	deflect := avoidance(s["Deflection"], s["EnemyAccuracy"], 100)
	if mods.Resolve("LuckyDeflect", nil).Known {
		deflect = rules.Number("lucky", deflect)
	}
	if recent, ok := e.Conditions["deflectedRecently"]; ok && !recent && mods.Resolve("FreshDeflect", nil).Known {
		deflect = 100
	}
	if e.Conditions["inStealth"] && mods.Resolve("StealthDeflect", nil).Known {
		deflect = 100
	}
	return deflect
}

// AttackChance применяется один раз при расчёте урона в секунду.
// Явное итоговое значение имеет приоритет даже при нулевом шансе.
func (e Encounter) AttackChance(s map[string]float64, mods modifier.List) float64 {
	penalty := mods.Resolve("RangePenalty", nil).Apply(e.distancePenalty(), modifier.Exact)
	s["AccuracyPenaltyPct"] = min(100, max(0, penalty))
	s["EffectiveAccuracy"] = rules.Number("accuracy_at_range", s["Accuracy"], s["AccuracyPenaltyPct"])
	if e.HitChance != nil {
		return *e.HitChance
	}
	if bonus := mods.Resolve("ExcessAccuracyCrit", nil); bonus.Known {
		raw := rules.Number("uncapped_hit_chance", s["EffectiveAccuracy"], s["EnemyEvasion"])
		s["UncappedHitChance"] = raw
		s["ExcessAccuracyBonus"] = max(0, raw-100) * bonus.Base / 100
	}
	if mods.Resolve("CannotEvade", nil).Known || e.Conditions["enemyPinned"] || s["EnemyEvasion"] == 0 {
		return 100
	}
	chance := rules.Number("player_hit_chance", s["EffectiveAccuracy"], s["EnemyEvasion"])
	s["EstimatedHitChance"] = chance
	return chance
}

const EstimateWarning = "Автоматические шансы попадания, уклонения, отклонения и снижение урона бронёй — оценки планировщика. Эффективное здоровье (EHP) рассчитано для серии одинаковых ударов без восстановления. Формулы не сверены с игрой."

func (r *Result) evaluateEncounter(p Plan) {
	level := p.AreaLevel
	if level == 0 {
		level = r.Level
	}
	s := r.Derived
	s["Armour"], s["Evasion"] = r.Totals.Armour, r.Totals.Evasion
	s["LifeUnreserved"], s["ManaUnreserved"] = r.Available.Life, r.Available.Mana
	for key, v := range r.Resistances {
		s[key] = v
	}
	p.Encounter.Apply(level, s, r.Modifiers)
	r.Issues = append(r.Issues, EstimateWarning)
	if p.Hit == nil || p.Hit.Kind != "melee" && p.Hit.Kind != "projectileAttack" {
		return
	}
	s["HitDPSBeforeAccuracy"] = r.Hit.DPS
	s["HitChance"] = p.Encounter.AttackChance(s, r.Modifiers)
	s["HitDPS"] = r.Hit.DPS * (s["HitChance"] / 100)
}
