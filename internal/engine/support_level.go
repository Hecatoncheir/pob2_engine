package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func (g *damageGroup) gemQuality(m build.Model) int {
	if q, ok := g.damage.Stats["EffectiveGemQuality"]; ok {
		return int(q)
	}
	if g.index <= 0 || g.index > len(m.Groups) || len(m.Groups[g.index-1].Gems) == 0 {
		return 0
	}
	return m.Groups[g.index-1].Gems[0].Quality
}

// Для отдельных мастерств совместимость с действием проверяет фильтр GGG.
// Число соседей Утреда считаем после исключения повторов и выключенных камней.
var levelKeys = map[string]int{
	"supported_lightning_skill_gem_level_+":                    -1,
	"supported_fire_skill_gem_level_+":                         -1,
	"supported_cold_skill_gem_level_+":                         -1,
	"supported_physical_skill_gem_level_+":                     -1,
	"supported_chaos_skill_gem_level_+":                        -1,
	"supported_active_skill_gem_level_+":                       -1,
	"supported_active_skill_gem_level_+_if_no_other_supports":  0,
	"supported_active_skill_gem_level_+_if_one_other_support":  1,
	"supported_active_skill_gem_level_+_if_two_other_supports": 2,
}

const qualityKey = "supported_active_skill_gem_quality_%"

func levelParam(k string) bool { _, ok := levelKeys[k]; return ok || k == qualityKey }

func (c *Calculator) supportLevels(gems []build.Gem) (level, quality int) {
	var parts []clientmeta.Part
	used := map[string]bool{}
	for _, g := range gems[1:] {
		rule, reason := c.supportRule(gems, g.ID, used)
		if !g.Enabled || reason != "" || rule.Costs[g.Level] <= 0 {
			continue
		}
		used[c.family(g.ID)] = true
		level += int(rule.Effects["lightningLevel"])
		if gems[0].ID == ragingSpiritsID {
			level += int(rule.Effects["minionLevel"])
		}
		if p, ok := supportPart(g.ID); ok && rule.Effects["lightningLevel"] == 0 && mappedSupport(g.ID) {
			parts = append(parts, p)
		}
	}
	extra, quality := levelFromParts(parts, len(used)-1)
	return level + extra, quality
}

func levelFromParts(parts []clientmeta.Part, neighbours int) (level, quality int) {
	for _, p := range parts {
		quality += int(p.Stats[qualityKey])
		for key, other := range levelKeys {
			if other < 0 || other == neighbours {
				level += int(p.Stats[key])
			}
		}
	}
	return
}

func (c *Calculator) supportedLevel(group build.Group, r *calculation.Result) build.Gem {
	g := group.Gems[0]
	if len(group.Gems) == 1 && g.ID != ragingSpiritsID && !clientmeta.HasTag(g.ID, "Melee") && !clientmeta.HasTag(g.ID, "Lightning") {
		return g
	}
	bonus, quality := c.supportLevels(group.Gems)
	if quality > 0 {
		g.Quality += quality
		r.Stats["EffectiveGemQuality"] = float64(g.Quality)
	}
	if clientmeta.HasTag(g.ID, "Melee") {
		bonus += int(r.Modifiers.Resolve("MeleeSkillLevel", nil).Base)
	}
	if g.ID == ragingSpiritsID {
		bonus += int(r.Modifiers.Resolve("MinionGemLevel", nil).Base)
	}
	if bonus == 0 && !clientmeta.HasTag(g.ID, "Lightning") {
		return g
	}
	return effectiveGem(g, r, bonus)
}
