package engine

import (
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const expressionGem = "Metadata/Items/Gem/SkillGemAscendancyElementalExpression"

const (
	expressionFire      = "ElementalExpressionFirePlayer"
	expressionCold      = "ElementalExpressionColdPlayer"
	expressionLightning = "ElementalExpressionLightningPlayer"
)

func describeExpression(r *calculation.Result, g build.Gem, source string) {
	a := clientmeta.Actions(g.ID)[0].Root
	for _, part := range a.Parts {
		switch part.ID {
		case expressionFire:
			r.Stats["ElementalExpressionFireAttackPct"] = part.Damage[g.Level] / 100
		case expressionCold:
			r.Stats["ElementalExpressionColdAttackPct"] = part.Damage[g.Level] / 100
		case expressionLightning:
			r.Stats["ElementalExpressionLightningAttackPct"] = part.Damage[g.Level] / 100
		}
	}
	warn(r, source, "«Выход стихии» требует выдавшего его узла восхождения и критического попадания в ближнем бою. Рассчитано одно попадание по цели. Поддержки, площадь и дополнительные цели пока не учтены.")
}

type expressionProc struct{ until, probability float64 }
type expressionState struct {
	enabled, eligible       bool
	level                   int
	weights                 map[string]float64
	cooldown, chance, casts float64
	recent                  []expressionProc
}

func (e *expressionState) setup(m build.Model, r *calculation.Result) {
	if r.Stats["ElementalExpression"] == 0 {
		return
	}
	e.enabled = true
	e.level = int(configured(m, "expressionLevel", 0))
	quality := 0
	if group := grantedGroup(m, expressionGem); group > 0 {
		g := m.Groups[group-1]
		e.level, quality = g.Gems[0].Level, g.Gems[0].Quality
		if slices.ContainsFunc(g.Gems[1:], func(s build.Gem) bool { return s.Enabled }) {
			warn(r, "rotation.expression", "Камни поддержки «Выхода стихии» пока не учитываются.")
		}
	}
	if e.level < 1 || e.level > 40 {
		return
	}
	a := clientmeta.Actions(expressionGem)[0].Root
	recovery := utilityModifiers(r).Resolve("CooldownRecovery", nil)
	recovery.Increased += a.QualityBonus(quality, "base_cooldown_speed_+%")
	e.cooldown = float64(a.Cooldown[e.level][1]) / 1000 / max(.01, recovery.Apply(1, modifier.Exact))
	e.chance = a.Parts[0].Stats["chance_to_be_trigger_elemental_expression_%"] / 100
	s := r.Stats
	total := max(1, s["Str"]+s["Dex"]+s["Int"])
	e.weights = map[string]float64{
		expressionFire:      s["Str"] / total,
		expressionLightning: s["Dex"] / total,
		expressionCold:      s["Int"] / total,
	}
	s["ElementalExpressionLevel"] = float64(e.level)
	s["ElementalExpressionCooldown"] = e.cooldown
}

// В интервале перезарядки возможен только один запуск. Вероятности
// предыдущих срабатываний в этом окне можно складывать без пересечений.
func (e *expressionState) available(now float64) float64 {
	e.recent = slices.DeleteFunc(e.recent, func(p expressionProc) bool { return p.until <= now+timeEpsilon })
	ready := 1.
	for _, p := range e.recent {
		ready -= p.probability
	}
	return max(0, ready)
}

func (e *expressionState) trigger(now float64, g *damageGroup) {
	if !e.enabled || g.minion || g.automatic || !clientmeta.HasTag(g.id, "Melee") {
		return
	}
	s := g.damage.Stats
	p := s["CritChance"] * s["HitChance"] / 10000
	if p <= 0 {
		return
	}
	e.eligible = true
	if e.weights == nil {
		return
	}
	prob := e.available(now) * (1 - math.Pow(1-min(1, p*e.chance), max(1, g.damage.Target.HitsPerUse)))
	if prob <= 0 {
		return
	}
	e.recent = append(e.recent, expressionProc{now + e.cooldown, prob})
	e.casts += prob
	g.expressionDamage += prob * e.hit(g, prob)
}

func (e *expressionState) hit(g *damageGroup, probability float64) float64 {
	a := clientmeta.Actions(expressionGem)[0].Root
	base := g.damage
	// Не переносим множитель и поддержки исходного камня на отдельную атаку.
	base.Mods = slices.DeleteFunc(slices.Clone(base.Mods), func(m modifier.Modifier) bool { return strings.HasPrefix(m.Source, "gem.") })
	base.Stats = maps.Clone(base.Stats)
	base.Stats["LinkedLevel"] = float64(e.level)
	// Каждая ветвь имеет собственный множитель и преобразование физического урона.
	var sum float64
	for _, part := range a.Parts {
		weight := e.weights[part.ID]
		if weight <= 0 {
			continue
		}
		a.Tags = nil
		if part.Has("is_area_damage") {
			a.Tags = []string{"Area"}
		}
		if part.Has("base_is_projectile") {
			a.Tags = []string{"Projectile"}
		}
		d := linkedHit{}.hit(base, a, part)
		result := d.Calculate(1, nil)
		sum += weight * result.Hits
		g.extraParts.AddScaled(result.Parts, probability*weight)
	}
	return sum
}

func (e *expressionState) report(r *calculation.Result, groups []*damageGroup, seconds float64) {
	if !e.enabled {
		return
	}
	r.Stats["ElementalExpressionCasts"] = e.casts
	if !e.eligible {
		return
	}
	if e.weights == nil {
		missing(r, "expressionLevel", "Укажите уровень «Выхода стихии» для срабатываний при критических ударах в ближнем бою.")
		return
	}
	for _, g := range groups {
		g.expressionDPS = g.expressionDamage / seconds
	}
	assumption(r, "tree.52448", "«Выход стихии» оценён по оружию и параметрам исходной атаки. Для каждой стихии учитывается одно попадание по цели без повторов от цепей.")
}
