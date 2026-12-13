package engine

import (
	"fmt"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

var supportStats = []struct{ key, stat, kind, label string }{
	{"cast", "Speed.spell", modifier.Increase, "Скорость сотворения чар"},
	{"castMore", "Speed.spell", modifier.More, "Множитель скорости сотворения чар"},
	{"spellDamage", "Damage.spell", modifier.More, "Множитель урона чар"},
	{"attack", "Speed.attack", modifier.Increase, "Скорость атаки"},
	{"attackDamage", "Damage.attack", modifier.More, "Множитель урона атак"},
	{"elemental", "Damage.elemental", modifier.More, "Множитель стихийного урона атак"},
	{"noCrit", "CannotCrit", modifier.Base, "Критические попадания невозможны"},
}

func (c *Calculator) family(id string) string {
	if key := c.rules[id].Family; key != "" {
		return key
	}
	return id
}

func (c *Calculator) addSupports(r *calculation.Result, index int, gems []build.Gem) {
	used := map[string]bool{}
	mana, known := r.Stats["BaseManaCost"]
	for i, g := range gems[1:] {
		if !g.Enabled {
			continue
		}
		source := gemSource(index, i+2, g)
		warnQuality(r, g, source)
		rule, reason := c.supportRule(gems[0].ID, g.ID, used)
		if reason != "" {
			warn(r, source, g.Name+" ("+g.ID+"). "+reason)
			known = false
			continue
		}
		used[c.family(g.ID)] = true
		percent, ok := rule.Costs[g.Level]
		if !ok || percent <= 0 {
			known = false
			warn(r, source, "Неизвестен множитель затрат поддержки "+g.ID+".")
			continue
		}
		mana *= float64(percent) / 100
		r.Modifiers.Add("ManaCost", modifier.More, float64(percent)-100, source)
		applySupport(r, source, g, rule)
	}
	if known {
		r.Stats["ManaCost"] = math.Floor(math.Nextafter(mana, math.Inf(1)))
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

func applySupport(r *calculation.Result, source string, g build.Gem, rule clientmeta.Support) {
	if len(rule.Effects) == 0 {
		warn(r, source, "В оценке урона не учтён эффект поддержки "+g.ID+".")
		return
	}
	for _, s := range supportStats {
		if value, ok := rule.Effects[s.key]; ok {
			r.Modifiers.Add(s.stat, s.kind, value, source)
		}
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
		value, ok := rule.Effects[s.key]
		if !ok {
			continue
		}
		label := s.label
		if s.key != "noCrit" {
			label += fmt.Sprintf(" %+g%%", value)
		}
		lines = append(lines, label)
	}
	return lines
}
