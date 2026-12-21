package engine

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
)

type marketResult struct {
	offers            []marketOffer
	price, score, gap float64
	stats, delta      map[string]float64
	warnings          []string
	failure           string
}

func (v marketResult) eligible() bool { return v.failure == "" && v.gap == 0 }

func (v marketResult) report(goal string) row {
	ids := make([]string, len(v.offers))
	for i, offer := range v.offers {
		ids[i] = offer.ID
	}
	out := row{"ids": ids, "price": v.price, "eligible": v.eligible(), "warnings": v.warnings}
	if v.failure != "" {
		out["error"] = v.failure
		return out
	}
	out["stats"], out["delta"], out["score"] = v.stats, v.delta, v.score
	out["efficiency"] = nil
	if goal != "cost" && v.price > 0 && !math.IsInf(v.score/v.price, 0) {
		out["efficiency"] = v.score / v.price
	}
	return out
}

func compareMarketResults(a, b marketResult) int {
	if (a.failure == "") != (b.failure == "") {
		if a.failure == "" {
			return -1
		}
		return 1
	}
	return cmp.Or(cmp.Compare(a.gap, b.gap), cmp.Compare(b.score, a.score), cmp.Compare(a.price, b.price), cmp.Compare(len(a.offers), len(b.offers)))
}

func (r *marketReview) assess(offers []marketOffer, price float64, after calculation.Result) marketResult {
	v := marketResult{offers: offers, price: price, stats: marketValues(after.Stats), delta: map[string]float64{}, warnings: r.newWarnings(after)}
	for k, newValue := range v.stats {
		if base, ok := r.before.Stats[k]; ok {
			v.delta[k] = newValue - base
		}
	}
	v.score = r.marketScore(v, after)
	v.checkGoal(r.options.Goal, r.before.Stats)
	if r.options.exceeds(price) {
		v.reject(1, "Превышен бюджет.")
	}
	v.checkTargets(r.options.Targets)
	v.protect(r.before.Stats)
	return v
}

func (o marketOptions) exceeds(price float64) bool {
	if o.Budget == nil {
		return false
	}
	// Несколько цен после пересчёта валют могут отличаться от суммы на единицы младшего разряда.
	limit := *o.Budget
	return price > limit && price-limit > 1e-14*limit
}

func (v *marketResult) reject(distance float64, reason string) {
	v.gap += distance
	v.warnings = append(v.warnings, reason)
}

func marketLabel(key string) string {
	for _, entry := range hoverStats {
		if entry.key == key {
			return strings.TrimSuffix(entry.label, " ≈")
		}
	}
	return key
}

func (v *marketResult) checkTargets(targets map[string]float64) {
	for _, key := range slices.Sorted(maps.Keys(targets)) {
		actual, known := v.stats[key]
		minimum := targets[key]
		if !known {
			v.reject(1, "Нет расчёта показателя «"+marketLabel(key)+"».")
		} else if actual < minimum {
			v.reject((minimum-actual)/max(1, math.Abs(minimum)), fmt.Sprintf("«%s» — %g, нужно не менее %g.", marketLabel(key), actual, minimum))
		}
	}
}

func (v *marketResult) checkGoal(goal string, base map[string]float64) {
	switch goal {
	case "damage":
		if base["FullDPS"] <= 0 {
			v.reject(1, "Для сравнения урона нужен положительный исходный суммарный DPS.")
		}
	case "defense":
		if base["EffectiveHitPool"] <= 0 {
			v.reject(1, "Для сравнения защиты нужен положительный исходный показатель эффективного здоровья.")
		}
	case "balanced", "":
		if base["FullDPS"] <= 0 && base["EffectiveHitPool"] <= 0 {
			v.reject(1, "Для сравнения требуются исходные показатели урона или защиты.")
		}
	}
}

func (v *marketResult) protect(base map[string]float64) {
	for _, key := range []string{"FullDPS", "EffectiveHitPool"} {
		_, was := base[key]
		if _, ok := v.stats[key]; was && !ok {
			v.reject(1, "Больше не рассчитывается показатель «"+marketLabel(key)+"».")
		}
	}
	for _, key := range []string{"LifeReservationDeficit", "ManaReservationDeficit", "SpiritReservationDeficit"} {
		if v.delta[key] > 0 {
			v.reject(1, "Вырос дефицит резервирования ресурса «"+marketLabel(strings.TrimSuffix(key, "ReservationDeficit"))+"».")
		}
	}
	v.protectResists(base)
}

func (v *marketResult) protectResists(base map[string]float64) {
	for _, element := range marketElements {
		k := element + "Resist"
		if base[k] >= base[k+"Max"] && v.stats[k] < max(base[k], v.stats[k+"Max"]) {
			v.reject(1, "Сопротивление «"+strings.TrimSuffix(marketLabel(k), ", %")+"» опустилось ниже достигнутого предела.")
		}
	}
}

func (r *marketReview) marketScore(v marketResult, after calculation.Result) float64 {
	switch r.options.Goal {
	case "issues":
		return float64(len(messages(r.before.Issues)) - len(messages(after.Issues)))
	case "cost":
		return -v.price
	case "damage":
		return r.relativeGain(v, "FullDPS")
	case "defense":
		return r.relativeGain(v, "EffectiveHitPool")
	}
	var total, n float64
	for _, key := range []string{"FullDPS", "EffectiveHitPool"} {
		if _, ok := v.delta[key]; ok && r.before.Stats[key] > 0 {
			total += r.relativeGain(v, key)
			n++
		}
	}
	return total / max(n, 1)
}

func (r *marketReview) relativeGain(v marketResult, key string) float64 {
	base := r.before.Stats[key]
	if base <= 0 {
		return 0
	}
	return 100 * v.delta[key] / base
}
