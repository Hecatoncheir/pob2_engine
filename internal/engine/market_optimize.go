package engine

import (
	"context"
	"maps"
	"slices"
)

// Для небольших наборов сохраняем все варианты. При большом числе сочетаний
// оставляем шесть лучших частичных комплектов и вариант без замен.
const marketBeamWidth = 6

type marketSearch struct {
	*marketReview
	best      marketResult
	evaluated int
	truncated bool
}

func (r *marketReview) optimize(ctx context.Context, single []marketResult, out row) {
	groups := r.groupsInBudget(single)
	search := marketSearch{marketReview: r, best: r.assess(nil, 0, r.before), evaluated: len(single)}
	beam := []marketResult{}
	bound := marketSearchLimit(groups)
	keys := slices.Sorted(maps.Keys(groups))
	for i, slot := range keys {
		next := search.extend(ctx, beam, groups[slot])
		if ctx.Err() != nil {
			return
		}
		slices.SortStableFunc(next, compareMarketResults)
		if len(next) > 0 && compareMarketResults(next[0], search.best) < 0 {
			search.best = next[0]
		}
		beam = next
		if len(beam) > bound && i+1 < len(keys) {
			beam = beam[:bound]
			search.truncated = true
		}
	}
	if search.best.eligible() {
		out["best"] = search.best.report(r.options.Goal)
	}
	out["evaluated"], out["truncated"] = search.evaluated, search.truncated
}

func marketSearchLimit(groups map[string][]marketResult) int {
	size := 1
	for _, group := range groups {
		size *= len(group) + 1
		if size > 256 {
			return marketBeamWidth
		}
	}
	return size
}

func (s *marketSearch) extend(ctx context.Context, beam, group []marketResult) []marketResult {
	next := append(slices.Clone(beam), group...)
	for _, partial := range beam {
		for _, v := range group {
			if ctx.Err() != nil {
				return nil
			}
			price := partial.price + v.price
			if s.options.exceeds(price) {
				continue
			}
			offers := append(slices.Clip(partial.offers), v.offers[0])
			next = append(next, s.tryOffers(ctx, offers, price))
			s.evaluated++
		}
	}
	return next
}

func (r *marketReview) groupsInBudget(single []marketResult) map[string][]marketResult {
	groups := map[string][]marketResult{}
	for _, v := range single {
		slot := v.offers[0].Slot
		if !r.options.exceeds(v.price) && slices.Contains(r.visible, slot) {
			groups[slot] = append(groups[slot], v)
		}
	}
	return groups
}
