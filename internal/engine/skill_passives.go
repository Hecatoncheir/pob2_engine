package engine

import (
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func closeProjectile(m build.Model, r *calculation.Result, kind string) {
	if kind != "projectileAttack" && kind != "projectileSpell" {
		return
	}
	bonus := r.Modifiers.Resolve("CloseProjectileHit", nil).Base
	if bonus <= 0 || configured(m, "enemyDistance", 2) > 2 {
		return
	}
	r.Modifiers.Add("Damage.projectile", modifier.Increase, bonus, "condition.closeProjectile")
	if m.Config["enemyDistance"].Value == "" {
		assumption(r, "config.enemyDistance", "Для попаданий снарядами вблизи принято расстояние 2 м. Его можно изменить в условиях.")
	}
}

// Качество нужно раньше расчёта свойств камня. Применяем прибавку
// к копии активных умений один раз для всех действий ротации.
func withSkillQuality(m build.Model, r *calculation.Result) build.Model {
	bonus := passiveQuality(m)
	if bonus <= 0 {
		return m
	}
	r.Stats["SkillQualityBonus"] = float64(bonus)
	m.Groups = slices.Clone(m.Groups)
	for i, group := range m.Groups {
		if len(group.Gems) == 0 || !group.Enabled || !group.Gems[0].Enabled {
			continue
		}
		m.Groups[i].Gems = slices.Clone(group.Gems)
		m.Groups[i].Gems[0].Quality += bonus
	}
	return m
}

func passiveQuality(m build.Model) int {
	nodes, _ := activeNodes(m)
	bonus := 0
	for _, id := range nodes {
		node, err := native.Lookup(m.Class, m.AscendancyID, id)
		if err != nil {
			continue
		}
		for _, line := range node.Lines {
			if strings.HasSuffix(line, " to Quality of all Skills") {
				bonus += int(modifier.Additional(line, "tree").Resolve("SkillQuality", nil).Base)
			}
		}
	}
	return bonus
}
