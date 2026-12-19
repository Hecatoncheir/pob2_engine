package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"math"
	"slices"
)

type vortexField struct {
	owner             *damageGroup
	start, end, ready float64
	contacts          int
}

func (f *fight) placeVortex(g *damageGroup) {
	s := g.damage.Stats
	at := f.now + s["VortexFlightSeconds"]
	limit := int(s["VortexLimit"])
	if at >= f.seconds || g.dot == nil || limit <= 0 {
		return
	}
	active := 0
	for i := len(f.vortices) - 1; i >= 0; i-- {
		v := f.vortices[i]
		if v.owner != g || v.end <= at {
			continue
		}
		active++
		if active >= limit {
			v.end = at
		}
	}
	f.gems.stats["VortexPeak"] = max(f.gems.stats["VortexPeak"], float64(min(limit, active+1)))
	f.vortices = append(f.vortices, &vortexField{owner: g, start: at, end: at + vortexDuration(s)})
}

// Объединяем интервалы после боя. Снаряд может досрочно завершить вихрь,
// пока другой продолжает наносить тот же постепенный урон.
func (f *fight) finishVortices() {
	for _, v := range f.vortices {
		v.owner.dot.apply(v.start, v.end-v.start, f.seconds)
	}
}

func (v *vortexField) accept(now float64, copied, returning bool) bool {
	if returning || now+timeEpsilon < v.start || now >= v.end || now+timeEpsilon < v.ready {
		return false
	}
	if copied && v.owner.id != blazingVortexID {
		return false
	}
	s := v.owner.damage.Stats
	v.contacts++
	v.ready = now + s["VortexContactCooldown"]
	if rate := s["VortexProjectilesPerSecond"]; rate > 0 {
		v.end = min(v.end, v.start+max(0, s["VortexHitLimit"]-float64(v.contacts))/rate)
	}
	if float64(v.contacts) >= s["VortexHitLimit"] {
		v.end = now
	}
	return true
}

func vortexAmmo(g *damageGroup) bool {
	if g.automatic || g.minion || g.rite != nil || !clientmeta.HasTag(g.id, "Attack") {
		return false
	}
	a := clientmeta.Attacks(g.id)
	if len(a) == 0 {
		return false
	}
	switch a[0].Weapon {
	case "bow", "crossbow":
		return !clientmeta.HasTag(g.id, "Rain")
	case "spear":
		return clientmeta.HasTag(g.id, "Projectile") && !clientmeta.HasTag(g.id, "Melee")
	}
	return false
}

// В сквозной траектории одна копия из кольца направлена к выбранной цели.
// Не возвращаем копию в тот же объект и не повторяем исходную атаку.
func (f *fight) copyShot(g *damageGroup, factor float64) bool {
	if !f.aimVortex || len(f.vortices) == 0 || !vortexAmmo(g) {
		return false
	}
	copied := false
	for _, v := range slices.Backward(f.vortices) {
		if !v.accept(f.now, copied, false) {
			continue
		}
		s := v.owner.damage.Stats
		f.gems.add("VortexRings", 1)
		f.gems.add("VortexProjectiles", math.Floor(s["VortexRingSize"]))
		factor *= max(0, 1+s["VortexCopiedDamagePct"]/100)
		copied = true
		if v.owner.id == tornadoShotID {
			break
		}
	}
	if copied {
		f.extraStrike(g, factor)
	}
	return copied
}
