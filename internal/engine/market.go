package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
)

type marketOffer struct {
	ID    string
	Slot  string
	Raw   string
	Price float64
	item  build.Item
}

type marketOptions struct {
	Slots    []string
	Items    []marketOffer
	Budget   *float64
	Goal     string
	Targets  map[string]float64
	Optimize bool
}

type marketReview struct {
	*Calculator
	model   build.Model
	before  calculation.Result
	options marketOptions
	visible []string
}

func (w *Workbench) market(ctx context.Context, method string, args row) (row, error) {
	var opt marketOptions
	raw, err := json.Marshal(args)
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(raw, &opt); err != nil {
		return nil, fmt.Errorf("проверьте параметры рынка: %w", err)
	}
	m, err := w.doc.Model()
	if err != nil {
		return nil, err
	}
	c := w.powerCalculator(m)
	before, err := c.Calculate(ctx, w.doc)
	if err != nil {
		return nil, err
	}
	review := marketReview{Calculator: c, model: m, before: before, options: opt}
	connected, _ := c.connected(m)
	for _, slot := range c.reportSlots(m, connected, before) {
		if slot["visible"] == true {
			review.visible = append(review.visible, str(slot, "name"))
		}
	}
	if method == "analyzeMarket" {
		return review.analyze(ctx)
	}
	return review.compare(ctx)
}

var marketStats = []string{
	"Life", "Mana", "Spirit", "Str", "Dex", "Int", "Armour", "Evasion", "EnergyShield",
	"FireResist", "ColdResist", "LightningResist", "ChaosResist", "FullDPS", "EffectiveHitPool",
	"LifeReservationDeficit", "ManaReservationDeficit", "SpiritReservationDeficit",
	"FireResistMax", "ColdResistMax", "LightningResistMax", "ChaosResistMax",
}

var marketElements = []string{"Fire", "Cold", "Lightning", "Chaos"}

func marketValues(stats map[string]float64) map[string]float64 {
	out := map[string]float64{}
	for _, key := range marketStats {
		if v, ok := stats[key]; ok {
			out[key] = v
		}
	}
	return out
}

func (r *marketReview) summary() row {
	return row{"source": source, "status": r.before.Status, "baseline": marketValues(r.before.Stats), "warnings": messages(r.before.Issues)}
}

func (r *marketReview) analyze(ctx context.Context) (row, error) {
	selected := r.options.Slots
	if len(selected) == 0 {
		selected = r.visible
	}
	rows := []row{}
	for i, slot := range selected {
		if !slices.Contains(r.visible, slot) || slices.Contains(selected[:i], slot) {
			return nil, fmt.Errorf("недоступный или повторный слот %q", slot)
		}
		detail, err := r.without(ctx, slot)
		if err != nil {
			return nil, err
		}
		rows = append(rows, detail)
	}
	out := r.summary()
	out["slots"] = rows
	return out, ctx.Err()
}

func (r *marketReview) without(ctx context.Context, slot string) (row, error) {
	m := r.model
	result := r.before
	var gear equipment
	if id := m.Slots[slot]; id > 0 {
		item, err := findItem(m, id)
		if err != nil {
			return nil, err
		}
		gear = r.parseItem(item.Raw)
		m.Slots = maps.Clone(m.Slots)
		delete(m.Slots, slot)
		result, err = r.calculateModel(ctx, m, calculation.Result{Stats: map[string]float64{}})
		if err != nil {
			return nil, err
		}
	}
	filters, err := r.suggestFilters(slot, m, result)
	if err != nil {
		return nil, err
	}
	base := gear.definition.Name
	if gear.unverified {
		base = ""
	}
	return row{"slot": slot, "name": gear.name, "base": base, "without": marketValues(result.Stats), "filters": filters,
		"warnings": r.newWarnings(result)}, nil
}

func (r *marketReview) newWarnings(after calculation.Result) []string {
	old := messages(r.before.Issues)
	return slices.DeleteFunc(messages(after.Issues), func(msg string) bool { return slices.Contains(old, msg) })
}

// Подсказка компенсирует потерю сопротивлений и предлагает закрыть
// самый большой оставшийся дефицит. Все пороги можно изменить при поиске.
func (r *marketReview) resistanceFilters(slot string, after map[string]float64) map[string]float64 {
	minima := map[string]float64{}
	var primary string
	var missing float64
	for _, element := range marketElements {
		key := element + "Resist"
		id := "pseudo.pseudo_total_" + strings.ToLower(element) + "_resistance"
		minima[id] = max(0, r.before.Stats[key]-after[key])
		gap := after[key+"Max"] - after[key] - minima[id]
		if gap > missing {
			primary, missing = id, gap
		}
	}
	if primary != "" && !strings.HasPrefix(slot, "Weapon ") {
		minima[primary] += min(30, missing)
	}
	return minima
}

func (r *marketReview) suggestFilters(slot string, m build.Model, after calculation.Result) ([]row, error) {
	if strings.HasPrefix(slot, "Flask ") || strings.HasPrefix(slot, "Charm ") {
		return []row{}, nil
	}
	index, err := tradeStats()
	if err != nil {
		return nil, err
	}
	minima := r.resistanceFilters(slot, after.Stats)
	if slot == "Amulet" || slot == "Body Armour" || strings.HasPrefix(slot, "Weapon ") {
		minima["explicit.stat_3981240776"] = after.Stats["SpiritReservationDeficit"]
	}
	ids := map[string]string{"Str": "strength", "Dex": "dexterity", "Int": "intelligence"}
	for _, need := range r.equipmentNeeds(m, after) {
		id := "pseudo.pseudo_total_" + ids[str(need, "stat")]
		minima[id] = need["missing"].(float64)
	}
	filters := []row{}
	for _, entry := range index.entries {
		if n := minima[entry.id]; n > 0 && entry.numeric {
			filters = append(filters, row{"id": entry.id, "min": math.Ceil(n), "label": entry.ru})
		}
	}
	return filters, nil
}
