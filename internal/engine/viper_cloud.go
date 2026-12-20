package engine

import (
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

type viperBites struct {
	owner                    *damageGroup
	hit                      *childAttack
	interval, duration, slow float64
	limit                    int
	pending                  bool
	expiry                   []float64
}

func (g *damageGroup) prepareVipers(hit *childAttack, p clientmeta.Part, level int) bool {
	s := g.damage.Stats
	if s["AcidLevel"]+s["GasSeconds"]+s["GasExplosionAttackPct"]+s["GasGrenadeLevel"] <= 0 && g.gas == nil {
		return false
	}
	v := &viperBites{owner: g,
		hit: hit, interval: p.Value(level, "cloud_of_vipers_apply_vipers_every_X_ms") / 1000,
		duration: p.Value(level, "cloud_of_vipers_vine_duration_ms") / 1000,
		slow:     p.Value(level, "cloud_of_vipers_base_movement_speed_+%_final_per_applied_stack"),
		limit:    int(p.Value(level, "cloud_of_vipers_maximum_number_of_vipers_allowed")),
	}
	if v.interval <= 0 || v.duration <= 0 || v.limit <= 0 {
		return false
	}
	g.vipers = v
	return true
}

func (f *fight) startVipers(g *damageGroup) {
	v := g.vipers
	if v == nil || v.pending {
		return
	}
	next := math.Inf(1)
	for _, c := range f.poison.clouds {
		if c.owner == g && c.end > f.now+timeEpsilon {
			next = min(next, max(c.contact, c.start, f.now)+v.interval)
		}
	}
	if next > f.seconds+timeEpsilon {
		return
	}
	v.pending = true
	f.queueAttack(scheduledAttack{at: next, event: v.bite})
}

func (v *viperBites) bite(f *fight) {
	v.pending = false
	g := v.hit.hit
	weight := 0.
	for _, c := range f.poison.clouds {
		if c.owner.vipers == v && max(c.start, c.contact)+v.interval <= f.now+timeEpsilon && c.end > f.now+timeEpsilon {
			weight = max(weight, c.weight)
		}
	}
	if weight <= 0 {
		f.startVipers(v.owner)
		return
	}
	v.expiry = slices.DeleteFunc(v.expiry, func(end float64) bool { return end <= f.now+timeEpsilon })
	if len(v.expiry) < v.limit {
		v.expiry = append(v.expiry, f.now+v.duration)
		v.hit.casts++
		f.extraStrike(g, min(1, weight))
		count := float64(len(v.expiry))
		s := f.gems.stats
		s["ViperPeak"] = max(s["ViperPeak"], count)
		s["ViperMovementSpeedPct"] = min(s["ViperMovementSpeedPct"], count*v.slow)
	}
	f.startVipers(v.owner)
}
