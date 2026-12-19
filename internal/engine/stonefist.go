package engine

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func stonefistAllocated(m build.Model) bool {
	nodes, _ := activeNodes(m)
	return slices.Contains(nodes, 39595)
}

type stonefistRange struct {
	Low, High, Start, End float64
	Stat                  string
}

var stonefistRules = map[string]bonusRule{
	"hand_wraps_damage_taken_+%_final_on_low_life":           {"StonefistLowLife", modifier.More},
	"hand_wraps_attack_damage_+%_final_on_low_mana":          {"StonefistLowMana", modifier.More},
	"attack_area_of_effect_+%":                               {"AttackArea", modifier.Increase},
	"chance_to_fire_1_additional_projectile_%_with_rollover": {"AdditionalProjectileChance", modifier.Base},
	"base_cooldown_speed_+%":                                 {"CooldownRecovery", modifier.Increase},
}

func transformGlove(m modifier.Modifier) (modifier.Modifier, bool) {
	if m.Kind != modifier.Base {
		return m, false
	}
	for _, tier := range ascendancyStats.Stonefist[m.Stat] {
		if m.Value < tier.Low || m.Value > tier.High {
			continue
		}
		rule, ok := stonefistRules[tier.Stat]
		if !ok {
			return m, false
		}
		fraction := (m.Value - tier.Low) / max(1, tier.High-tier.Low)
		m.Value = math.Round(tier.Start + fraction*(tier.End-tier.Start))
		m.Stat, m.Kind = rule.stat, rule.kind
		return m, true
	}
	return m, false
}

// Меняем только расчётную копию. Сохраняем исходную строку в редакторе.
// Если у двух уровней свойства разная ширина, положение внутри диапазона
// приходится оценивать по значению в документе.
func stonefist(level int, e *equipment, r *calculation.Result, source string) {
	if strings.Contains(e.definition.ID, "FourGlovesDexIntAscendancy") {
		return
	}
	out := stonefistBase(level, e)
	for _, m := range e.mods {
		if m.Source == "base" {
			continue
		}
		if strings.HasPrefix(m.Source, "rune.") {
			out = append(out, m)
			continue
		}
		v, ok := transformGlove(m)
		if !ok {
			gloveIssue(r, source+"."+m.Source, m)
			continue
		}
		out = append(out, v)
		recordTransformedStat(r.Stats, v)
	}
	if len(e.local) > 0 {
		warn(r, source, "Для Каменных кулаков учтена защита базы по уровню. Итоговые значения исходной базы и местные усиления не перенесены.")
	}
	e.mods = out
	assumption(r, source, "Каменные кулаки заменяют базу перчаток. Уровень свойства определён по диапазону клиента, значение внутри нового диапазона оценено пропорционально.")
}

func gloveIssue(r *calculation.Result, path string, m modifier.Modifier) {
	tiers := ascendancyStats.Stonefist[m.Stat]
	if m.Kind == modifier.Base && len(tiers) > 0 && (m.Stat == "LifeBonus" || m.Stat == "ManaBonus") {
		low := tiers[0].Low
		for _, tier := range tiers {
			low = min(low, tier.Low)
		}
		if m.Value < low {
			diagnostic(r, "invalid", path, fmt.Sprintf("Для Каменных кулаков значение %s (%g) ниже первого диапазона клиента (от %g). Проверьте свойство перчаток.", m.Stat, m.Value, low))
			return
		}
	}
	warn(r, path, fmt.Sprintf("Не определена замена свойства перчаток %s (%g) для Каменных кулаков.", m.Stat, m.Value))
}

func stonefistBase(level int, e *equipment) modifier.List {
	var out modifier.List
	base := math.Floor(float64(level) / 2)
	quality := 1 + e.quality/100
	out.Add("Evasion", modifier.Base, math.Floor(3*base*quality), "base")
	out.Add("EnergyShield", modifier.Base, math.Floor(base*quality), "base")
	return out
}

func stonefistEffects(m build.Model, r *calculation.Result, mana float64) {
	s := r.Stats
	life := min(s["LifeUnreserved"], configured(m, "initialLife", s["LifeUnreserved"]))
	lowLife := life <= s["Life"]*.35
	if explicit := m.Config["lowLife"].Value; explicit != "" {
		lowLife = explicit == "true"
	}
	for _, v := range []struct {
		key, stat string
		active    bool
	}{
		{"StonefistLowLife", "DamageTaken", lowLife},
		{"StonefistLowMana", "Damage.attack", mana <= s["Mana"]*.35},
	} {
		if bonus := r.Modifiers.Resolve(v.key, nil); bonus.Known {
			s[v.key+"Pct"] = bonus.Apply(100, modifier.Exact) - 100
			if v.active {
				r.Modifiers.Add(v.stat, modifier.More, s[v.key+"Pct"], "item.stonefist")
			}
		}
	}
}

func recordTransformedStat(s map[string]float64, v modifier.Modifier) {
	s["StonefistTransformed"]++
	if v.Stat == "AdditionalProjectileChance" {
		s["StonefistExtraProjectileChance"] = v.Value
	}
}
