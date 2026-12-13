package engine

import (
	"fmt"
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type pointCondition struct {
	id, label string
	max       int
}

var pointConditions = []pointCondition{
	{"questPassives", "Обычные очки за задания без очков наборов", 1000},
	{"weaponPassives", "Очки наборов оружия за задания", 1000},
	{"ascendancyTrials", "Полученные пары очков восхождения (0–4)", 4},
}

func isPointCondition(key string) bool {
	return slices.ContainsFunc(pointConditions, func(p pointCondition) bool { return p.id == key })
}

func addPointBudget(m build.Model, r *calculation.Result) {
	var values [3]int
	for i, p := range pointConditions {
		raw := m.Config[p.id].Value
		if raw == "" {
			continue
		}
		n, ok := parseNumber(raw)
		if !ok || n < 0 || n > float64(p.max) || math.Trunc(n) != n {
			warn(r, "config."+p.id, fmt.Sprintf("«%s» требует целого числа от 0 до %d. Бюджет очков не рассчитан.", p.label, p.max))
			return
		}
		values[i] = int(n)
	}
	rewards := native.Rewards{Passives: values[0], Weapon: values[1], Trials: values[2]}
	budget, err := native.PointBudget(m.Level, rewards, [4]int(pointCounts(m, r.Stats)), r.Modifiers)
	if err != nil {
		warn(r, "points", err.Error())
		return
	}
	putBudget(r, budget)
}

func putBudget(r *calculation.Result, b native.Budget) {
	for i, key := range []string{"CommonPoints", "Weapon1Points", "Weapon2Points", "AscendancyPoints"} {
		r.Stats[key] = float64(b.Used[i])
		r.Stats[key+"Limit"] = float64(b.Limits[i])
		r.Stats[key+"Remaining"] = float64(b.Remaining[i])
		r.Stats[key+"Excess"] = float64(b.Excess[i])
	}
	for _, line := range b.Warnings {
		warn(r, "points", line)
	}
}
