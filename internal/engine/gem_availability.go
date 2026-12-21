package engine

import (
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/gamedata"
)

func unavailableName(name string) bool {
	return name == "Coming Soon" || name == "Removed Skill" || hiddenName(name, "")
}

func (g gem) unavailable() bool {
	description := strings.TrimSpace(g.Description)
	return gamedata.UnobtainableReason(g.ID) != "" || unavailableName(g.Name) || hiddenName("", g.RU) ||
		strings.HasPrefix(description, "DNT-UNUSED") || description == "Disabled, does nothing."
}

func unavailableGems(gems []gem) map[string]bool {
	ids := make(map[string]bool)
	for _, g := range gems {
		if g.unavailable() {
			ids[g.ID] = true
		}
	}
	return ids
}

// Оставляем исходный документ и номера гнёзд без изменений. Выключаем
// недоступные камни до расчёта резервирования, стоимости и вторичных групп.
func (c *Calculator) availableSkills(m build.Model, r *calculation.Result) build.Model {
	if len(m.Groups) == 0 {
		return m
	}
	groups := slices.Clone(m.Groups)
	for i, group := range groups {
		if !included(group, true) {
			continue
		}
		groups[i].Gems = c.availableGroup(group.Gems, i+1, r)
	}
	prepareCasters(groups, r)
	m.Groups = groups
	return m
}

func (c *Calculator) availableGroup(gems []build.Gem, index int, r *calculation.Result) []build.Gem {
	var copyGems []build.Gem
	for j, g := range gems {
		if !g.Enabled {
			continue
		}
		reason := c.disabledGem(gems, g)
		if reason == "" {
			continue
		}
		if copyGems == nil {
			copyGems = slices.Clone(gems)
		}
		copyGems[j].Enabled = false
		diagnostic(r, "unavailable", gemSource(index, j+1, g), reason+" "+g.ID)
	}
	if copyGems != nil {
		return copyGems
	}
	return gems
}
