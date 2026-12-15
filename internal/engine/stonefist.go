package engine

import (
	"fmt"
	"math"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

type stonefistRange struct {
	Low, High, Start, End float64
	Stat                  string
}

var stonefistRules = map[string]bonusRule{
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
			warn(r, source+"."+m.Source, fmt.Sprintf("Не определена замена свойства перчаток %s (%g) для Каменных кулаков.", m.Stat, m.Value))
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

func stonefistBase(level int, e *equipment) modifier.List {
	var out modifier.List
	base := math.Floor(float64(level) / 2)
	quality := 1 + e.quality/100
	out.Add("Evasion", modifier.Base, math.Floor(3*base*quality), "base")
	out.Add("EnergyShield", modifier.Base, math.Floor(base*quality), "base")
	return out
}

func recordTransformedStat(s map[string]float64, v modifier.Modifier) {
	s["StonefistTransformed"]++
	if v.Stat == "AdditionalProjectileChance" {
		s["StonefistExtraProjectileChance"] = v.Value
	}
}
