package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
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

// MonsterVarieties задаёт обе величины в единицах мира, 10 единиц на метр.
// Время на сближение входит в длительность жизни каждого духа.
func (v *ragingSpirits) setupApproach(m build.Model, r *calculation.Result, mods modifier.List) {
	profile := clientmeta.RagingSpirit()
	speed := mods.Resolve("MinionMovementSpeed", nil).Apply(profile.MoveSpeed/10, modifier.Exact)
	reach := profile.AttackReach / 10
	distance := configured(m, "ragingDistance", 0)
	target := configured(m, "ragingTargetSpeed", 0)
	if m.Config["enemyMoving"].Value == "true" && m.Config["ragingTargetSpeed"].Value == "" {
		missing(r, "ragingTargetSpeed", "Для движущейся цели укажите скорость удаления от духов. Пока расстояние сокращается как для неподвижной цели.")
	}
	v.contact(distance-reach, max(0, speed)-target)
	r.Stats["RagingTargetSpeed"] = target
	r.Stats["RagingSpiritContactSeconds"] = max(0, min(v.duration, v.escape)-v.approach)
	r.Stats["RagingSpiritSpeed"] = max(0, speed)
	r.Stats["RagingSpiritReach"] = reach
	r.Stats["RagingSpiritApproachSeconds"] = v.approach
	v.replace = m.Config["ragingReplaceOldest"].Value == "true"
	policy := "На пределе дополнительные призывы пропускаются."
	if v.replace {
		policy = "На пределе новый дух заменяет старейшего. Его будущие удары отменяются."
	}
	assumption(r, "rotation.raging.limit", policy+" Поведение на пределе выбрано в условиях боя.")
}

// Расстояние отсчитывается от границы удара. Дух может не догнать
// противника или потерять контакт до окончания своего времени жизни.
func (v *ragingSpirits) contact(gap, closing float64) {
	v.escape = v.duration
	if gap > 0 {
		v.approach = v.duration
		if closing > 0 {
			v.approach = gap / closing
		}
		return
	}
	if closing < 0 {
		v.escaping = true
		v.escape = gap / closing
	}
}

func (p *rotationPlan) checkSpiritSources(r *calculation.Result) {
	v := p.fight.gems.raging
	if v == nil {
		return
	}
	found := v.meta.period > 0
	for _, g := range p.manual {
		if !ragingSource(g) {
			continue
		}
		if clientmeta.HasTag(g.id, "Projectile") {
			found = true
			continue
		}
		if clientmeta.HasTag(g.id, "Area") {
			found = true
			v.checkRadius(r, g)
		}
	}
	if !found {
		missing(r, "ragingMetaCastRate", "Для призыва духов добавьте огненные чары с областью или снарядами либо задайте частоту и параметры чар мета-приспешника.")
	}
}

func (v *ragingSpirits) checkRadius(r *calculation.Result, g *damageGroup) {
	if g.damage.Stats["SkillRadius"] <= 0 && v.radius <= 0 {
		missing(r, "ragingAreaRadius", "Укажите радиус огненных чар для призыва духов.")
	}
}
