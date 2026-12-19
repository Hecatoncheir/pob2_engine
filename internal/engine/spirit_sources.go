package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type spiritSource struct {
	caster                               damageGroup
	next, period, radius, hits, summoned float64
	extraUses                            map[*damageGroup]float64
}

func (v *ragingSpirits) setupSources(m build.Model, r *calculation.Result) {
	v.radius = 10 * configured(m, "ragingAreaRadius", 0)
	v.extra = configured(m, "ragingExtraHits", 0)
	rate := configured(m, "ragingMetaCastRate", 0)
	if rate <= 0 {
		return
	}
	v.meta.period = 1 / rate
	v.meta.next = v.meta.period
	v.meta.radius = 10 * configured(m, "ragingMetaRadius", 0)
	v.meta.hits = configured(m, "ragingMetaProjectileHits", 0)
	if v.meta.radius+v.meta.hits <= 0 {
		missing(r, "ragingMetaRadius", "Укажите радиус или число попаданий огненных чар мета-приспешника.")
	}
	assumption(r, "rotation.raging.meta", "Чары мета-приспешника применяются через равные интервалы. Область и снаряды делят предел призыва одного применения. Урон самих внешних чар не добавляется.")
}

func (f *fight) metaSpirits() {
	v := f.gems.raging
	if v == nil || v.meta.next <= 0 || v.meta.next > f.now+timeEpsilon {
		return
	}
	src := &v.meta
	src.next += src.period
	src.caster.uses++
	before := v.summoned
	if v.step > 0 {
		v.summon(f, &src.caster, int(math.Floor(src.radius/v.step)))
	}
	f.spiritsFromHits(&src.caster, src.hits)
	src.summoned += v.summoned - before
}

// Урон духа до сопротивления уже включает критические удары приспешника.
// Модификаторы поджога героя и его критический шанс сюда не попадают.
func (g *damageGroup) spiritFire() native.SkillDamage {
	h := g.actor
	return native.SkillDamage{Target: singleTarget(g.damage.Target), Stats: map[string]float64{
		"FireAverage": h.fire, "CritChance": h.chance, "CritBonus": h.bonus, "HitChance": 100,
	}}
}

func (f *fight) spiritIgnition(g *damageGroup, n float64) {
	if g.actor.fire <= 0 || g.damage.Target.Threshold <= 0 {
		return
	}
	hit := damageGroup{damage: g.spiritFire()}
	for range int(n) {
		prior := f.stack(&hit)
		g.ignitions = append(g.ignitions, native.FireAttempt{At: f.now, Prior: prior})
	}
}
