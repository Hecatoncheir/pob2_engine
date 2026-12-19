package engine

import (
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
)

type vortexPath struct {
	aim                    bool
	count                  int
	distance, period, next float64
	source                 *damageGroup
}

func (p *rotationPlan) prepareVortexPath(m build.Model, r *calculation.Result) {
	v := &p.fight.vortexPath
	v.aim = m.Config["aimVortex"].Value == "true"
	v.count = int(configured(m, "vortexPathCount", 1))
	v.distance = configured(m, "vortexCopyDistance", 0)
	if configured(m, "vortexProjectilesPerSecond", 0) <= 0 {
		return
	}
	group := int(configured(m, "vortexProjectileGroup", 0))
	hasVortex := false
	for _, g := range p.manual {
		hasVortex = hasVortex || projectileVortexElement(g.id) != ""
		if g.index == group && vortexAmmo(g) {
			v.source = g
		}
	}
	if !hasVortex {
		return
	}
	if v.source == nil {
		missing(r, "vortexProjectileGroup", "Учтены кольца и расход прочности. Для урона внешних снарядов задайте номер активной группы с выстрелом из лука, самострела или броском копья.")
	} else {
		assumption(r, "rotation.vortex.external", "Внешний поток снарядов использует характеристики выбранной атаки. Копии не расходуют ману и не добавляют применений атаки.")
	}
}

func (v *vortexPath) start(at, rate float64) {
	if rate <= 0 || v.next > 0 {
		return
	}
	v.period = 1 / rate
	v.next = at + v.period
}

func (f *fight) externalVortexShot() {
	v := &f.vortexPath
	if v.next <= 0 || v.next > f.now+timeEpsilon {
		return
	}
	v.next += v.period
	if f.routeVortex(v.source, 1) {
		f.gems.add("VortexExternalAbsorbed", 1)
	}
	for _, field := range slices.Backward(f.vortices) {
		if field.lane < v.count && field.end > f.now {
			return
		}
	}
	v.next = 0
}

func (f *fight) copyShot(g *damageGroup, factor float64) bool {
	return f.vortexPath.aim && len(f.vortices) > 0 && vortexAmmo(g) && f.routeVortex(g, factor)
}

// Только одна копия каждого кольца идёт по заданной прямой. Каждый вихрь
// встречается на ней один раз. Обычный торнадо завершает цепочку копий.
func (f *fight) routeVortex(g *damageGroup, factor float64) bool {
	path := &f.vortexPath
	depth := 0
	reach := 0.
	for _, v := range slices.Backward(f.vortices) {
		if v.lane >= path.count || !v.accept(f.now, depth > 0, false) {
			continue
		}
		s := v.owner.damage.Stats
		depth++
		f.gems.add("VortexRings", 1)
		f.gems.add("VortexProjectiles", math.Floor(s["VortexRingSize"]))
		factor *= max(0, 1+s["VortexCopiedDamagePct"]/100)
		reach = s["VortexCopyRange"]
		if depth >= path.count || v.owner.id == tornadoShotID {
			break
		}
	}
	if depth == 0 {
		return false
	}
	f.gems.add("VortexRecopies", float64(depth-1))
	if path.distance > reach+timeEpsilon {
		f.gems.add("VortexOutOfRange", 1)
	} else if g != nil {
		f.extraStrike(g, factor)
		f.gems.add("VortexShotsAtTarget", 1)
	}
	return true
}
