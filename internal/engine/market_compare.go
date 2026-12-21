package engine

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
)

func (o marketOptions) validate() error {
	if len(o.Items) < 1 || len(o.Items) > 50 {
		return fmt.Errorf("передайте от 1 до 50 предложений")
	}
	if o.Budget != nil && *o.Budget < 0 {
		return fmt.Errorf("бюджет не может быть отрицательным")
	}
	switch o.Goal {
	case "", "balanced", "damage", "defense", "issues":
	case "cost":
		if len(o.Targets) == 0 {
			return fmt.Errorf("для подбора по цене задайте минимумы характеристик")
		}
	default:
		return fmt.Errorf("неизвестная цель %q", o.Goal)
	}
	for key := range o.Targets {
		if !slices.Contains(marketStats, key) {
			return fmt.Errorf("неизвестная характеристика %q", key)
		}
	}
	return nil
}

func (r *marketReview) prepareOffers(ctx context.Context) error {
	seen := map[string]bool{}
	last := 0
	for _, item := range r.model.Items {
		last = max(last, item.ID)
	}
	for i := range r.options.Items {
		if err := ctx.Err(); err != nil {
			return err
		}
		v := &r.options.Items[i]
		if err := v.prepare(seen); err != nil {
			return err
		}
		seen[v.ID] = true
		v.item = build.Item{ID: last + i + 1, Raw: v.Raw}
		r.preparedItems[v.Raw] = r.parseItem(v.Raw)
	}
	return nil
}

func (r *marketReview) compare(ctx context.Context) (row, error) {
	if err := r.options.validate(); err != nil {
		return nil, err
	}
	if err := r.prepareOffers(ctx); err != nil {
		return nil, err
	}
	out := r.summary()
	single := []marketResult{}
	for _, v := range r.options.Items {
		single = append(single, r.tryOffers(ctx, []marketOffer{v}, v.Price))
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	slices.SortStableFunc(single, compareMarketResults)
	items := make([]row, 0, len(single))
	for _, result := range single {
		offer := result.offers[0]
		item := result.report(r.options.Goal)
		item["id"], item["slot"], item["name"] = offer.ID, offer.Slot, r.parseItem(offer.Raw).name
		items = append(items, item)
	}
	out["items"], out["evaluated"], out["truncated"] = items, len(items), false
	if r.options.Optimize {
		r.optimize(ctx, single, out)
	}
	return out, ctx.Err()
}

// Каждый комплект проверяется целиком, в том числе когда один предмет
// обеспечивает характеристики, необходимые для другого.
func (r *marketReview) tryOffers(ctx context.Context, offers []marketOffer, price float64) marketResult {
	model := r.model
	model.Items = slices.Clip(model.Items)
	model.Slots = maps.Clone(model.Slots)
	for _, v := range offers {
		model.Items = append(model.Items, v.item)
		model.Slots[v.Slot] = v.item.ID
	}
	after, err := r.validateSet(ctx, model, offers)
	if err != nil {
		return marketResult{offers: offers, price: price, failure: err.Error(), warnings: []string{}}
	}
	return r.assess(offers, price, after)
}

func (r *marketReview) validateSet(ctx context.Context, m build.Model, offers []marketOffer) (calculation.Result, error) {
	for _, v := range offers {
		if !slices.Contains(r.visible, v.Slot) {
			return calculation.Result{}, fmt.Errorf("слот %q недоступен в активном наборе", v.Slot)
		}
		if err := r.checkSlot(ctx, m, v.Slot, r.parseItem(v.Raw)); err != nil {
			return calculation.Result{}, err
		}
	}
	result, err := r.calculateModel(ctx, m, calculation.Result{Stats: map[string]float64{}})
	if err != nil {
		return result, err
	}
	return result, r.validateRetained(ctx, m, result)
}

// При снижении характеристик прежние вещи тоже могут перестать подходить.
func (r *marketReview) validateRetained(ctx context.Context, m build.Model, after calculation.Result) error {
	if !r.requirementsChanged(after) {
		return nil
	}
	for _, slot := range slots {
		id := m.Slots[slot]
		if id == 0 || id != r.model.Slots[slot] {
			continue
		}
		if err := r.retainedAttributes(ctx, m, slot, id); err != nil {
			return fmt.Errorf("%s: %w", slot, err)
		}
	}
	return nil
}

func (r *marketReview) requirementsChanged(after calculation.Result) bool {
	for _, key := range []string{"Str", "Dex", "Int"} {
		if after.Stats[key] < r.before.Stats[key] {
			return true
		}
	}
	for _, key := range []string{"AttributeRequirementsPct", "MartialRequirementsPct"} {
		if after.Stats[key] > r.before.Stats[key] {
			return true
		}
	}
	return r.before.Modifiers.Resolve("IgnoreGloveRequirements", nil).Known && !after.Modifiers.Resolve("IgnoreGloveRequirements", nil).Known
}

func (v *marketOffer) prepare(seen map[string]bool) error {
	if strings.TrimSpace(v.ID) == "" || seen[v.ID] {
		return fmt.Errorf("пустой или повторный идентификатор %q", v.ID)
	}

	if v.Price < 0 || v.Price > 1e12 {
		return fmt.Errorf("проверьте цену предложения %q", v.ID)
	}
	v.Raw = strings.TrimSpace(v.Raw)
	if len(v.Raw) > 65536 {
		return fmt.Errorf("текст предложения %q превышает 65536 байт", v.ID)
	}
	return nil
}

func (r *marketReview) retainedAttributes(ctx context.Context, m build.Model, slot string, id int) error {
	item, err := findItem(m, id)
	if err != nil {
		return err
	}
	base := r.parseItem(item.Raw)
	if base.requires() == [3]int{} {
		return nil
	}
	return r.checkAttributes(ctx, m, slot, base)
}
