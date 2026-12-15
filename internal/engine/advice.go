package engine

import (
	"maps"
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
)

// Порог по надетым базам нужен для подбора направлений развития.
// Полная проверка замены исключает бонусы заменяемого предмета отдельно.
func (c *Calculator) equipmentNeeds(m build.Model, r calculation.Result) []row {
	equipped := c.equipped(m)
	var req [3]int
	for _, slot := range slices.Sorted(maps.Keys(equipped)) {
		item, err := findItem(m, equipped[slot])
		if err != nil || slot == "Gloves" && r.Modifiers.Resolve("IgnoreGloveRequirements", nil).Known {
			continue
		}
		base := c.parseItem(item.Raw)
		probe := calculation.Result{Stats: maps.Clone(r.Stats)}
		applyMartialRequirements(base, &probe)
		mergeRequirements(&req, base.requires(), probe.Stats["AttributeRequirementsPct"])
	}
	out := []row{}
	for i, key := range []string{"Str", "Dex", "Int"} {
		if req[i] > 0 {
			out = append(out, row{"stat": key, "minimum": req[i], "missing": max(0, float64(req[i])-r.Stats[key])})
		}
	}
	return out
}
func mergeRequirements(maxima *[3]int, req [3]int, percent float64) {
	for i, v := range req {
		maxima[i] = max(maxima[i], int(math.Floor(float64(v)*max(0, 1+percent/100))))
	}
}
