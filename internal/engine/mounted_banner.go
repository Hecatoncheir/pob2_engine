package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Character.ot, Pathfinding.base_speed = 37 единиц клиента в секунду.
const baseRideSpeed = 3.7

func mountedBannerStats(m build.Model, r *calculation.Result, a clientmeta.Action, g build.Gem) {
	s := r.Stats
	ride, banner := a.Parts[0], a.Parts[2]
	bonus := func(k string) float64 {
		base := banner.Value(g.Level, "mounted_charge_banner_"+k)
		return r.Modifiers.Resolve("BannerAuraMagnitude", nil).Apply(base, modifier.Exact)
	}
	s["MountedBannerMovementPct"] = bonus("base_movement_velocity_+%")
	s["MountedBannerStunPct"] = bonus("hit_damage_stun_multiplier_+%")
	s["MountedBannerThresholdPct"] = bonus("stun_threshold_+%")
	speed := r.Modifiers.Resolve("MovementSpeed", nil)
	speed.Increased += ride.Value(g.Level, "mounted_charge_movement_speed_+%") + s["MountedBannerMovementPct"]
	s["MountedSpeedMetres"] = max(0, speed.Apply(baseRideSpeed, modifier.Exact))
	const radius = "active_skill_base_area_of_effect_radius"
	scale := math.Sqrt(max(0, r.Modifiers.Resolve("SkillArea", nil).Apply(1, modifier.Exact)))
	s["MountedBannerRadius"] = banner.Value(g.Level, radius) * scale / 10
	s["MountedContactRadius"] = (ride.Value(g.Level, radius) + a.QualityBonus(g.Quality, radius)) * scale / 10
	s["MountedTargetMetres"] = configured(m, "mountedTargetDistance", -1)
	s["MountedTurnMetres"] = configured(m, "mountedTurnDistance", 0)
	s["MountedAllyMetres"] = configured(m, "mountedAllyDistance", 0)
	s["MountedBannerSeconds"] = r.Modifiers.Resolve("SkillDuration", nil).Apply(s["MountedBannerSeconds"], modifier.Exact)
}

type mountedAura struct {
	start, until, stun, threshold float64
	allyUntil                     float64
}

func (a mountedAura) thresholdFactor(now float64) float64 {
	if now < a.start || now >= a.until {
		return 1
	}
	return 1 + a.threshold/100
}

func (a mountedAura) bonus(now float64) float64 {
	if now < a.start || now >= a.until {
		return 0
	}
	return a.stun
}

// Координаты отсчитываются от старта. После разворота путь продолжается
// в обратную сторону, в том числе за начальную точку.
type ridePath struct{ speed, duration, turn float64 }

func (p ridePath) legs() (float64, float64) {
	length := p.speed * p.duration
	if p.turn <= 0 || p.turn >= length {
		return length, 0
	}
	return p.turn, length - p.turn
}

func (p ridePath) contacts(target, radius float64) []float64 {
	if target < 0 {
		return []float64{p.duration}
	}
	out, back := p.legs()
	if target-radius > out+timeEpsilon {
		return nil
	}
	if p.speed <= 0 {
		return []float64{0}
	}
	times := []float64{max(0, target-radius) / p.speed}
	gap := out - target - radius
	if gap > timeEpsilon && back+timeEpsilon >= gap {
		times = append(times, (out+gap)/p.speed)
	}
	return times
}

func (p ridePath) coverage(ally, radius, placed float64) float64 {
	out, back := p.legs()
	if p.speed <= 0 {
		if ally <= radius {
			return p.duration + placed
		}
		return 0
	}
	overlap := func(a, b float64) float64 { return max(0, min(b, ally+radius)-max(a, ally-radius)) }
	seconds := (overlap(0, out) + overlap(out-back, out)) / p.speed
	if math.Abs(out-back-ally) <= radius+timeEpsilon {
		seconds += placed
	}
	return seconds
}

func (f *fight) ride(g *damageGroup, end float64) {
	s := g.damage.Stats
	start := end - s["MountedRideSeconds"]
	path := ridePath{s["MountedSpeedMetres"], s["MountedRideSeconds"], s["MountedTurnMetres"]}
	// Новое знамя прекращает действие старого в момент начала движения.
	f.gems.add("MountedAllyAuraSeconds", -max(0, f.mounted.allyUntil-start))
	f.mounted = mountedAura{start: start, until: end + s["MountedBannerSeconds"], stun: s["MountedBannerStunPct"], threshold: s["MountedBannerThresholdPct"]}
	placed := min(s["MountedBannerSeconds"], max(0, f.seconds-end))
	out, back := path.legs()
	if math.Abs(out-back-s["MountedAllyMetres"]) <= s["MountedBannerRadius"]+timeEpsilon {
		f.mounted.allyUntil = end + placed
	}
	f.gems.add("MountedDistanceMetres", path.speed*path.duration)
	f.gems.add("MountedAllyAuraSeconds", path.coverage(s["MountedAllyMetres"], s["MountedBannerRadius"], placed))
	for _, offset := range path.contacts(s["MountedTargetMetres"], s["MountedContactRadius"]) {
		f.until(min(end, start+offset))
		if f.dead {
			return
		}
		g.launchPayload(f, chariotAction, f.now)
		f.gems.add("MountedContacts", 1)
	}
}
