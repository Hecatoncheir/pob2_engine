package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"math"
	"slices"
)

const spearfieldHazard = "SpearfieldHazardPlayer"

type spearfieldContact struct {
	delay, lifetime, penalty, slow, interval, chance float64
	placed, before, contacts, limit, extra           int
	active                                           []*fieldSpear
	rearms, maims                                    remainder
	maimUntil                                        float64
}

type fieldSpear struct {
	field      *spearfieldContact
	start, end float64
	repeats    int
}

func (g *damageGroup) prepareSpearfield(m build.Model, r *calculation.Result, place clientmeta.Part) {
	g.damage.Target.HitsPerUse = 1
	a := clientmeta.Actions(g.id)[0].Root
	level := g.series.level
	limit := max(place.Value(level, "spear_wall_maximum_active_spears"), place.Value(level, "bonespear_field_maximum_active_spears"))
	quality := g.gemQuality(m)
	chance := g.bonus("Rearm") + a.QualityBonus(quality, "hazard_rearm_surpassing_%_chance")
	v := &spearfieldContact{
		contacts: int(configured(m, "hazardsCrossed", 0)), limit: int(limit),
		delay: configured(m, "hazardDelay", 1), lifetime: g.damage.Stats["SkillEffectSeconds"],
		penalty: place.Value(level, "hazard_damage_+%_final_for_first_500_ms_when_not_killed_by_self") / 100,
		slow:    clientmeta.Hazards().Maim[0] + place.Value(level, "spearfield_maim_slows_an_additional_%"),
		chance:  min(1, max(0, chance/100)), extra: int(configured(m, "trapRearms", 0)),
	}
	v.placement(m, r, g.damage.Stats["SkillRadius"], place.Value(level, "spear_wall_cm_per_spear"))
	v.interval = max(v.delay, g.bonus("HazardArmSeconds"))
	if v.delay < g.bonus("HazardArmSeconds") || v.delay >= v.lifetime {
		v.contacts = 0
	}
	g.series.spearfield = v
	assumption(r, "attack.spearfield", "Учитываются копья на пути цели. Задержка до контакта задаёт и промежуток между повторными касаниями. Вероятность взведения накапливается по событиям.")
}

func (v *spearfieldContact) placement(m build.Model, r *calculation.Result, radius, spacing float64) {
	placed := int(configured(m, "fieldSpearsPlaced", 0))
	before := int(configured(m, "fieldSpearsBeforePath", 0))
	v.placed = v.contacts
	if placed == 0 && radius > 0 && spacing > 0 {
		// Радиус в дециметрах, шаг создания копий в сантиметрах.
		placed = min(v.limit, int(math.Floor(radius*10/spacing+timeEpsilon)))
		r.Stats["FieldSpearsPerUse"] = float64(placed)
		assumption(r, "attack.spearfield.geometry", "Число копий рассчитано по радиусу и шагу из таблицы умения. Порядок задаётся положением пути цели, по умолчанию пересекаются первые копья.")
	}
	if placed == 0 {
		warn(r, "attack.spearfield.geometry", "Укажите число копий за применение и их положение относительно пути цели. Пока учтены только пересекаемые копья.")
		return
	}
	if placed > v.limit || before+v.contacts > placed {
		missing(r, "fieldSpearsPlaced", "Число копий до пути и на пути не должно превышать число установленных копий, а оно не должно превышать предел поля.")
		return
	}
	v.placed, v.before = placed, before
	assumption(r, "attack.spearfield.layout", "Копья на пути цели устанавливаются подряд после указанного числа копий вне пути. При переполнении поля первыми исчезают старейшие.")
}

func (f *fight) scheduleSpearfield(g *damageGroup, factor float64) {
	v := g.series.spearfield
	if v == nil || v.limit <= 0 {
		return
	}
	v.active = slices.DeleteFunc(v.active, func(p *fieldSpear) bool { return p.end <= f.now })
	for i := range min(v.placed, v.limit) {
		if len(v.active) == v.limit {
			v.active[0].end = f.now
			v.active = v.active[1:]
			f.gems.add("FieldSpearsReplaced", 1)
		}
		p := &fieldSpear{field: v, start: f.now, end: f.now + v.lifetime}
		v.active = append(v.active, p)
		f.gems.add("FieldSpearsPlaced", 1)
		if i >= v.before && i < v.before+v.contacts {
			f.queueAttack(scheduledAttack{hit: g, at: f.now + v.delay, factor: factor, spear: p})
		}
	}
}

func (p *fieldSpear) trigger(f *fight, e scheduledAttack) {
	if f.now >= p.end {
		return
	}
	v := p.field
	factor := e.factor
	if f.now-p.start < .5-timeEpsilon {
		factor *= 1 + v.penalty
	}
	f.extraStrike(e.hit, factor)
	if v.maims.take(min(1, e.hit.damage.ExpectedHits())) > 0 {
		end := min(f.seconds, f.now+clientmeta.Hazards().Maim[2])
		f.gems.add("FieldMaimSeconds", max(0, end-max(f.now, v.maimUntil)))
		v.maimUntil = end
		f.gems.stats["FieldMaimSlowPct"] = v.slow
	}
	if p.repeats >= v.extra || v.interval <= 0 || v.rearms.take(v.chance) == 0 {
		p.end = f.now
		return
	}
	p.repeats++
	e.at = f.now + v.interval
	f.gems.add("FieldRearms", 1)
	if e.at < p.end {
		f.queueAttack(e)
	}
}
