package engine

import (
	"maps"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Пересчитываем диапазоны с прибавкой к уже имеющимся увеличениям.
// Базовый DPS и следующие атаки остаются без одноразового усиления.
func parryHit(r *calculation.Result, kind, element string, base float64) {
	key := "AfterMeleeParry"
	if kind == "melee" {
		key = "AfterProjectileParry"
	}
	bonus := r.Modifiers.Resolve(key, nil).Increased
	if bonus <= 0 {
		return
	}
	next := *r
	next.Stats = maps.Clone(r.Stats)
	next.Modifiers = slices.Clone(r.Modifiers)
	next.Modifiers.Add("Damage.attack", modifier.Increase, bonus, "parry.next")
	hit, err := combinedHit(&next, kind, element)
	if err == nil {
		r.Stats[key+"Factor"] = hit.Average / base
		r.Stats["AverageDamageAfterParry"] = hit.Average
	}
}

type parryState struct {
	melee, projectile bool
	uses              float64
}

func (p *parryState) consume(s map[string]float64) float64 {
	if p.melee && s["AfterMeleeParryFactor"] > 0 {
		p.melee = false
		p.uses++
		return s["AfterMeleeParryFactor"]
	}
	if p.projectile && s["AfterProjectileParryFactor"] > 0 {
		p.projectile = false
		p.uses++
		return s["AfterProjectileParryFactor"]
	}
	return 1
}
