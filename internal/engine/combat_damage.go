package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// Прямой урон относится к моменту попадания, длительный — к интервалу действия.
// Одна группа может включать несколько действий с разными типами урона.
// Их вклад распределяется только между собственными попаданиями.
type combatKey struct {
	group int
	skill string
}

type damageProfile struct {
	totalDPS, impactDPS  float64
	poisonDPS, igniteDPS float64
	direct, ongoing      native.HitParts
}

func scaledParts(parts native.HitParts, amount float64) native.HitParts {
	var result native.HitParts
	if sum := parts.Total(); sum > 0 {
		result.AddScaled(parts, amount/sum)
	}
	return result
}

func (p *damageProfile) addHits(g *damageGroup, c native.Contribution, hit, wound, wither float64) {
	p.direct.AddScaled(c.Parts, hit)
	p.direct.AddScaled(scaledParts(g.extraParts, g.surgeDPS+g.expressionDPS), hit)
	p.direct.Add("Physical", wound)
	p.direct.Add("Chaos", wither)
	if c.BreakBonus <= 0 {
		return
	}
	if g.armour.bonusParts.Total() > 0 {
		p.direct.AddScaled(scaledParts(g.armour.bonusParts, c.BreakBonus), 1)
		return
	}
	var affected native.HitParts
	for element, amount := range c.Parts.ByType {
		if element == "Physical" || g.damage.Target.ArmourBreakAll || element == "Fire" && g.damage.Target.ArmourBreakFire {
			affected.Add(element, amount)
		}
	}
	p.direct.AddScaled(scaledParts(affected, c.BreakBonus), 1)
}

func (p *damageProfile) addEffects(g *damageGroup, dot, bleed, poison, ignite float64) {
	p.poisonDPS += poison
	p.igniteDPS += ignite
	p.ongoing.Add("Physical", bleed)
	p.ongoing.Add("Chaos", poison)
	if ignite > 0 {
		p.ongoing.Add(g.damage.IgniteType(), ignite)
	}
	if dot > 0 {
		var parts native.HitParts
		if g.dot != nil {
			parts = g.dot.parts
		}
		if g.actor != nil && g.damage.DotType != "" {
			parts.Add(g.damage.DotType, g.actor.dot)
		}
		parts.Add(g.damage.DotType, g.damage.OngoingDPS())
		p.ongoing.AddScaled(scaledParts(parts, dot), 1)
	}
}

// Сохраняем исходную сумму интервала для графика и оценки времени убийства.
// Если состав неизвестен, остаток показывается в интерфейсе отдельным цветом.
func addBin(log *calculation.CombatLog, index int, amount float64, parts native.HitParts) {
	log.Bins[index] += amount
	if amount <= 0 {
		return
	}
	for element, v := range scaledParts(parts, amount).ByType {
		log.DamageByType[index][element] += v
	}
}
