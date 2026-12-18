package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

type wardDrops struct {
	gain, delay, cooldown, ready, limit float64
	kills, stops                        remainder
	onKill, onStop                      float64
	queue                               []float64
}

func wardRemnants(m build.Model, r *calculation.Result, g build.Gem, a clientmeta.Action, local modifier.List, source string) {
	p := a.Parts[0]
	if r.Stats["WardRemnantGain"] > 0 {
		warn(r, source, "Повторный источник сгустков рунической защиты не складывается с первым.")
		return
	}
	remnantSources(m, r, p)
	s := r.Stats
	s["WardRemnantGain"] = remnantGain(local, r.Modifiers, p.Value(g.Level, "ward_remnants_gain_per_globe"))
	s["WardRemnantDelay"] = configured(m, "remnantPickupSeconds", 0) + local.Resolve("RemnantDelayMS", nil).Base/1000
	if m.Config["skipRemnants"].Value == "true" || configured(m, "remnantDistancePct", 0) > 100+local.Resolve("RemnantPickupRange", nil).Increased {
		s["WardRemnantDelay"] = s["WardRemnantDuration"]
	}
	s["WardOverflowPct"] = configured(m, "wardOverflowPct", 50)
	assumption(r, source, "Шансы сгустков от убийств и обездвиживания накапливаются отдельно. По умолчанию переполнение ограничено половиной максимума рунической защиты, предел можно уточнить.")
}

func (t *gemTimeline) setupWardDrops(s map[string]float64) {
	v := &t.wardDrops
	v.onKill = s["WardRemnantOnKillPct"] / 100
	v.onStop = s["WardRemnantOnImmobilisePct"] / 100
	v.cooldown = s["WardRemnantCooldown"]
	v.limit = s["MaxRunicWard"] * (1 + s["WardOverflowPct"]/100)
	v.gain, v.delay = s["WardRemnantGain"], s["WardRemnantDelay"]
}

func (f *fight) createWardDrop(kill bool) {
	v := &f.gems.wardDrops
	if v.gain <= 0 {
		return
	}
	if kill {
		if v.kills.take(v.onKill) < 1 {
			return
		}
	} else {
		if f.now+timeEpsilon < v.ready || v.stops.take(v.onStop) < 1 {
			return
		}
		v.ready = f.now + v.cooldown
	}
	f.gems.add("WardRemnantsCreated", 1)
	if v.delay >= f.gems.stats["WardRemnantDuration"] {
		return
	}
	v.queue = append(v.queue, f.now+v.delay)
	f.collectWardDrops()
}

func (f *fight) collectWardDrops() {
	v := &f.gems.wardDrops
	for len(v.queue) > 0 && v.queue[0] <= f.now+timeEpsilon {
		v.queue = v.queue[1:]
		if !f.takeRemnant("Ward", v.gain) {
			continue
		}
		ward := f.chainState.pool(f)
		amount := min(v.gain, math.Max(0, v.limit-*ward))
		*ward += amount
		f.gems.add("WardRemnantsCollected", 1)
		f.gems.add("WardFromRemnants", amount)
	}
}

func refillWard(current, capacity, gain float64) float64 {
	// Восстановление не расходует уже набранное переполнение.
	return min(max(current, capacity), current+gain)
}
