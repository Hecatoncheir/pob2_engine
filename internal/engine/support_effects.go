package engine

import (
	"fmt"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

var supportStats = rules.Group("support")

func (c *Calculator) family(id string) string {
	if key := c.rules[id].Family; key != "" {
		return key
	}
	return id
}

// В импортированной сборке у поддержки может быть указано качество,
// хотя у её единственного действия нет шкалы GrantedEffectQualityStats.
func supportQuality(r *calculation.Result, g build.Gem, source string) {
	if g.Quality == 0 {
		return
	}
	chains := clientmeta.Actions(g.ID)
	if len(chains) == 1 && len(chains[0].Linked) == 0 && len(chains[0].Root.Quality) == 0 {
		if _, ok := clientmeta.SupportFor(g.ID); ok {
			diagnostic(r, "info", source+".quality", "Для этой поддержки в таблице клиента нет прибавок от качества.")
			return
		}
	}
	warnQuality(r, g, source)
}

func (c *Calculator) addSupports(m build.Model, r *calculation.Result, index int, gems []build.Gem) {
	used := map[string]bool{}
	mana, known := r.Stats["BaseManaCost"]
	for i, g := range gems[1:] {
		if !g.Enabled {
			continue
		}
		source := gemSource(index, i+2, g)
		supportQuality(r, g, source)
		rule, reason := c.supportRule(gems[0].ID, g.ID, used)
		if reason != "" {
			warn(r, source, g.Name+" ("+g.ID+"). "+reason)
			if r.Stats["LinkedLevel"] == 0 {
				known = false
			}
			continue
		}
		used[c.family(g.ID)] = true
		if rule.Effects["seals"] > 0 && gems[0].ID != orbID {
			warn(r, source, "Печати Высвобождения пока учитываются только у Сферы бурь.")
		}
		percent, ok := rule.Costs[g.Level]
		if !ok || percent <= 0 {
			known = false
			warn(r, source, "Неизвестен множитель затрат поддержки "+g.ID+".")
			continue
		}
		mana *= float64(percent) / 100
		r.Modifiers.Add("ManaCost", modifier.More, float64(percent)-100, source)
		if _, ok := heraldHit(gems[0].ID); ok && heraldGlobal(g.ID) {
			continue
		}
		if r.Stats["LinkedLevel"] > 0 && linkedSupport(r, g, source) {
			continue
		}
		if attackSupport(r, g, source, gems[0].ID) {
			continue
		}
		if applyLimitSupport(r, gems[0].ID, g, source) {
			continue
		}
		if len(rule.Effects) == 0 && (supportAction{m, r, source}).apply(g.ID) {
			continue
		}
		applySupport(r, source, g, rule, m.Config["enemyBleeding"].Value == "true")
	}
	countEffects(r, m)
	if known {
		mana = r.Modifiers.Resolve("SkillCost", nil).Apply(mana, modifier.Exact)
		life := mana * r.Modifiers.Resolve("LifeInstead", nil).Base / 100
		r.Stats["ManaCost"] = math.Floor(math.Nextafter(max(0, mana-life), math.Inf(1)))
		if life > 0 {
			r.Stats["LifeCost"] = r.Modifiers.Resolve("SkillLifeCost", nil).Apply(life, modifier.Floor)
		}
	}
}

func (c *Calculator) supportRule(active, id string, used map[string]bool) (clientmeta.Support, string) {
	rule, ok := c.rules[id]
	switch {
	case !ok:
		return rule, "Нет условий поддержки в таблицах клиента."
	case !rule.Matches(active):
		return rule, "Тип умения не соответствует требованиям поддержки."
	case used[c.family(id)]:
		return rule, "Повторная поддержка этой группы не учтена."
	default:
		return rule, ""
	}
}

func applySupport(r *calculation.Result, source string, g build.Gem, rule clientmeta.Support, bleeding bool) {
	if len(rule.Effects) == 0 {
		warn(r, source, "В оценке урона не учтён эффект поддержки "+g.ID+".")
		return
	}
	if rule.Effects["openWound"] > 0 {
		assumption(r, source, "Влияние открытой раны оценено по средней длительности кровотечения на цели. Бонус относится к физическому урону.")
	}
	if rule.Effects["extraProjectiles"] > 0 {
		assumption(r, source+".projectiles", "Дополнительные снаряды учтены в количестве. Для одной цели рассчитано одно попадание, без перекрытий.")
	}
	if rule.Effects["noElementalAilments"] > 0 {
		r.Stats["ElementalFocus"] = 1
	}
	for _, s := range supportStats {
		if !bleeding && s.Condition == "bleeding" {
			continue
		}
		if value, ok := rule.Effects[s.Key]; ok {
			r.Modifiers.Add(s.Stat, s.Kind, s.Apply(value), source)
		}
	}
}

func supportLabel(key string, value float64) string {
	switch key {
	case "rageStrike", "echoes", "bonusBolts", "extraProjectiles", "extraPoison", "minionLevel", "living", "static", "shockExposure", "seals", "lightningLevel":
		return fmt.Sprintf(" %+g", value)
	case "noElementalAilments", "wetShock", "noCrit", "noBleed", "ignoreFire", "retainLifeLeech", "elementalManaLeech", "noChargeSpend":
		return ""
	default:
		return fmt.Sprintf(" %+g%%", value)
	}
}

func supportLines(id string, level int) []string {
	rule, ok := clientmeta.SupportFor(id)
	if !ok {
		return nil
	}
	var lines []string
	if cost := rule.Costs[level]; cost > 0 {
		lines = append(lines, fmt.Sprintf("Множитель затрат — %d%%", cost))
	}
	for _, s := range supportStats {
		value, ok := rule.Effects[s.Key]
		if !ok {
			continue
		}
		label := s.Label + supportLabel(s.Key, s.Apply(value))
		lines = append(lines, label)
	}
	return lines
}
