package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Максимум указан в KeywordPopups, Ordnance, снимок 27398086.
const defaultOrdnance = 3

func prepareScrap(m build.Model, r *calculation.Result, g build.Gem, a clientmeta.Action, local modifier.List, source string) {
	p, s := a.Parts[0], r.Stats
	chance := p.Value(g.Level, "surpassing_chance_%_to_gain_x_scrap_part_remnants_on_grenade_or_trap_detonation")
	cost := p.Stats["x_scrap_parts_become_1_ordnance"]
	if chance <= 0 || cost <= 0 {
		warn(r, source, "Неизвестны шанс получения обломков или стоимость единицы боезапаса.")
		return
	}
	s["ScrapChance"] = chance
	s["ScrapPerOrdnance"] = cost
	s["ScrapDurationSeconds"] = p.Stats["base_remnant_duration_ms"] / 1000
	s["OrdnanceLimit"] = defaultOrdnance + math.Floor(a.QualityBonus(g.Quality, "skill_buff_grants_maximum_ordnance_+"))
	s["InitialOrdnance"] = min(s["OrdnanceLimit"], configured(m, "initialOrdnance", 0))
	s["ScrapPickupRangePct"] = local.Resolve("RemnantPickupRange", nil).Increased
	s["ScrapDelaySeconds"] = local.Resolve("RemnantDelayMS", nil).Base / 1000
	s["ScrapExtraChance"] = local.Resolve("RemnantExtraChance", nil).Base
	s["ScrapEffect"] = local.Resolve("RemnantEffect", nil).Apply(1, modifier.Exact)
	if m.Config["skipRemnants"].Value != "true" && configured(m, "remnantDistancePct", 0) <= 100+s["ScrapPickupRangePct"] {
		s["CollectScrap"] = 1
	}
	assumption(r, source, "Обломки в пределах досягаемости подбираются сразу. Избыток при полном боезапасе теряется. Когда обычных применений нет, боезапас позволяет обойти перезарядку, сохраняя затраты ресурсов.")
}

type scrapStock struct {
	pickup                                                    func(string, float64) bool
	chance, extra, delay, cost, limit, effect                 float64
	available, parts, gained, spent, created, collected, lost float64
	skip                                                      bool
	drops, bonus                                              remainder
	pending                                                   []scrapPickup
}

type scrapPickup struct{ at, count float64 }

func scrapFrom(s map[string]float64) scrapStock {
	return scrapStock{
		chance: s["ScrapChance"] / 100, extra: s["ScrapExtraChance"] / 100,
		delay: s["ScrapDelaySeconds"], cost: s["ScrapPerOrdnance"], limit: s["OrdnanceLimit"],
		effect: s["ScrapEffect"], available: s["InitialOrdnance"], skip: s["CollectScrap"] == 0,
	}
}

func (v *scrapStock) drop(now, weight float64) {
	if v.cost <= 0 {
		return
	}
	n := v.drops.take(weight * v.chance)
	if n <= 0 {
		return
	}
	n += v.bonus.take(n * v.extra)
	v.created += n
	if v.skip {
		return
	}
	v.collected += n
	if v.delay > 0 {
		v.pending = append(v.pending, scrapPickup{now + v.delay, n})
		return
	}
	v.convert(n)
}

func (v *scrapStock) collect(now float64) {
	for len(v.pending) > 0 && v.pending[0].at <= now+timeEpsilon {
		v.convert(v.pending[0].count)
		v.pending = v.pending[1:]
	}
}

func (v *scrapStock) convert(n float64) {
	if v.pickup != nil {
		for range int(n) {
			if !v.pickup("Scrap", v.effect) {
				n--
			}
		}
	}
	v.parts += n * v.effect
	units := math.Floor((v.parts + timeEpsilon) / v.cost)
	v.parts = max(0, v.parts-units*v.cost)
	gain := min(units, v.limit-v.available)
	v.gained += gain
	v.available += gain
	v.lost += units - gain
}

func (f *fight) stockReady(a *useStock, s map[string]float64) bool {
	a.refill(f.now, s)
	return a.stock > 0 || f.scrap.available > 0
}

func (f *fight) useOrdnance(a *useStock, s map[string]float64) {
	if a.stock > 0 {
		a.take(f.now, s)
		return
	}
	f.scrap.available--
	f.scrap.spent++
}

// Бомба или ловушка может дать недостающий обломок до того, как
// восстановится обычное применение. Тогда нужно заново выбрать действие.
func (f *fight) scrapBoundary(next float64) float64 {
	v := &f.scrap
	if v.cost <= 0 || v.skip {
		return next
	}
	if len(v.pending) > 0 {
		next = min(next, v.pending[0].at)
	}
	return f.hazards.trapBoundary(f.grenadeBoundary(next))
}

func (v *scrapStock) report(s map[string]float64) {
	if v.cost <= 0 {
		return
	}
	s["ScrapCreated"] = v.created
	s["ScrapCollected"] = v.collected
	s["ScrapRemaining"] = v.parts
	s["OrdnanceGained"] = v.gained
	s["OrdnanceLost"] = v.lost
	s["OrdnanceSpent"] = v.spent
	s["OrdnanceRemaining"] = v.available
}
