package native

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Клиент GGG, подсказка HeavyStun. Множители физического урона и
// ближнего боя независимы. В расчёт входит только урон попаданий.
func (d SkillDamage) HeavyStun(hits float64, melee, projectile bool) float64 {
	return d.HeavyStunWithBonus(hits, melee, projectile, 0)
}

// HeavyStunWithBonus добавляет временное увеличение к постоянным прибавкам.
func (d SkillDamage) HeavyStunWithBonus(hits float64, melee, projectile bool, increased float64) float64 {
	if hits <= 0 {
		return 0
	}
	physical := 0.
	if all := d.hits(1); all > 0 {
		physical = min(1, max(0, d.physicalHit()/all))
	}
	gain := hits * (1 + .5*physical)
	inc := d.Mods.Resolve("StunBuildup", nil)
	inc.Increased += increased
	if melee {
		gain *= 1.5
		inc.Increased += d.Mods.Resolve("MeleeStunBuildup", nil).Increased
	}
	if projectile {
		inc.Increased += d.Mods.Resolve("ProjectileStunBuildup", nil).Increased
	}
	// Вклад критических ударов в урон отличается от их доли по количеству.
	crit := percent(d.Stats["CritChance"]) / 100
	bonus := d.Stats["CritBonus"] / 100
	share := crit * (1 + bonus) / max(.01, 1+crit*bonus)
	critical := d.Mods.Resolve("CritStunBuildup", nil).Apply(1, modifier.Exact)
	return max(0, inc.Apply(gain, modifier.Exact)*(1+share*(critical-1)))
}
