package engine

import (
	"maps"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// В KeywordPopups клиента 27353744 усиление даёт на 30% больше
// физического урона и похищение 30% физического урона в виде здоровья.
func vampiricDamage(d native.SkillDamage, weight float64) native.SkillDamage {
	bonus := d.Stats["PhysicalAverage"] * .30 * weight
	d.Stats = maps.Clone(d.Stats)
	d.Stats["PhysicalAverage"] += bonus
	d.Stats["AverageDamage"] += bonus
	return d
}

// Интервал общий для всех ударных умений персонажа.
func (f *fight) vampiricBoost(g *damageGroup, factor float64) bool {
	interval := g.bonus("VampiricInterval")
	if g.minion || !clientmeta.HasTag(g.id, "Strike") {
		return false
	}
	if g.bonus("VampiricEveryStrike") == 0 && (interval <= 0 || f.now < f.vampiricReady) {
		return false
	}
	if interval > 0 && g.bonus("VampiricEveryStrike") == 0 {
		f.vampiricReady = f.now + interval
	}
	g.vampiricHits++
	g.vampiricWeight += factor
	g.damage = vampiricDamage(g.damage, 1)
	return true
}
