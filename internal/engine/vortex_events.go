package engine

import "github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"

type vortexField struct {
	owner             *damageGroup
	start, end, ready float64
	contacts, lane    int
}

func (f *fight) placeVortex(g *damageGroup) {
	s := g.damage.Stats
	at := f.now + s["VortexFlightSeconds"]
	limit := int(s["VortexLimit"])
	if at >= f.seconds || g.dot == nil || limit <= 0 {
		return
	}
	volley := min(limit, max(1, int(s["VortexVolley"]+g.bonus("AdditionalProjectiles"))))
	active := 0
	for i := len(f.vortices) - 1; i >= 0; i-- {
		v := f.vortices[i]
		if v.owner != g || v.end <= at {
			continue
		}
		active++
		if active+volley > limit {
			v.end = at
		}
	}
	f.gems.stats["VortexPeak"] = max(f.gems.stats["VortexPeak"], float64(min(limit, active+volley)))
	f.gems.add("VortexCreated", float64(volley))
	// Ближайший к цели вихрь обрабатывается последним на пути снаряда.
	for lane := 0; lane < volley; lane++ {
		f.vortices = append(f.vortices, &vortexField{owner: g, start: at, end: at + s["Duration"], lane: lane})
	}
	f.vortexPath.start(at, s["VortexProjectilesPerSecond"])
}

// Объединяем интервалы после боя. Снаряд может досрочно завершить вихрь,
// пока другой продолжает наносить тот же постепенный урон.
func (f *fight) finishVortices() {
	for _, v := range f.vortices {
		if v.lane == 0 && f.vortexPath.distance <= v.owner.damage.Stats["VortexDamageRadius"]+timeEpsilon {
			v.owner.dot.apply(v.start, v.end-v.start, f.seconds)
		}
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
