package engine

import (
	"cmp"
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// KeywordPopups клиента 27398086. Каждая стадия живёт восемь секунд.
// Для n независимых попыток усредняем min(успехи, 5), а не ограничиваем
// уже усреднённое число успехов. Вероятности от пяти объединены.
func stackExpectations(count int, chance float64) []float64 {
	expected := make([]float64, count+1)
	probabilities := [5]float64{1}
	for n := 1; n <= count; n++ {
		expected[n] = expected[n-1]
		for k := len(probabilities) - 1; k >= 0; k-- {
			gained := probabilities[k] * chance
			expected[n] += gained
			probabilities[k] -= gained
			if k+1 < len(probabilities) {
				probabilities[k+1] += gained
			}
		}
	}
	return expected
}

// При неизвестных отметках времени распределяем события по серединам
// равных интервалов. Старт боя без заранее полученных стадий.
func puppetStacks(revivals int, seconds, chance float64) float64 {
	if revivals <= 0 || seconds <= 0 {
		return 0
	}
	type event struct {
		at    float64
		delta int
	}
	events := make([]event, 0, revivals*2)
	for i := range revivals {
		at := (float64(i) + .5) * seconds / float64(revivals)
		events = append(events, event{at, 1}, event{min(seconds, at+8), -1})
	}
	slices.SortFunc(events, func(a, b event) int { return cmp.Compare(a.at, b.at) })
	expected := stackExpectations(revivals, chance)
	var total, last float64
	active := 0
	for _, e := range events {
		total += (e.at - last) * expected[active]
		active += e.delta
		last = e.at
	}
	return total / seconds
}

func puppetBonus(m build.Model, r *calculation.Result, chance float64, source string) {
	s := r.Stats
	if chance <= s["PuppetMasterChancePct"] {
		return
	}
	count := int(math.Floor(configured(m, "minionRevivals", 0)))
	stacks := puppetStacks(count, configured(m, "rotationSeconds", 10), chance/100)
	gain := stacks - s["PuppetMasterAverageStacks"]
	s["PuppetMasterChancePct"] = chance
	s["PuppetMasterAverageStacks"] = stacks
	s["CommandMovementPenaltyReductionPct"] = stacks * 10
	if gain > 0 {
		r.Modifiers.Add("MinionAttackSpeed", modifier.Increase, gain*3, source)
		r.Modifiers.Add("MinionCastSpeed", modifier.Increase, gain*3, source)
		r.Modifiers.Add("MinionMovementSpeed", modifier.Increase, gain*2, source)
		r.Modifiers.Add("CommandSpeed", modifier.Increase, gain*10, source)
		r.Modifiers.Add("CommandDamage", modifier.Increase, gain*10, source)
	}
	assumption(r, source, "Для Кукловода укажите число возрождений за бой. Скорости и урон приказов рассчитаны по среднему числу стадий при равномерных возрождениях.")
}
