package engine

import (
	"fmt"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

const detonateID = "Metadata/Items/Gems/SkillGemDetonate"

func usesDetonate(m build.Model) bool {
	for _, g := range m.Groups {
		if included(g, false) && g.Gems[0].ID == detonateID {
			return true
		}
	}
	return false
}

func detonateStats(r *calculation.Result, g build.Gem, source string) {
	a := clientmeta.Actions(g.ID)[0].Root
	p := a.Parts[0]
	cast := a.Timing(g.Level).Cast
	if cast <= 0 || clientmeta.Level(g.ID, g.Level).Mana < 0 {
		warn(r, source, "Нет времени или цены подрыва для этого уровня.")
		return
	}
	s := r.Stats
	s["DetonateSeconds"] = cast
	s["DetonateBaseRadius"] = p.Value(g.Level, "active_skill_base_area_of_effect_radius") / 10
	s["DetonateAreaMorePct"] = p.Value(g.Level, "machinations_area_of_effect_+%_final") + a.QualityBonus(g.Quality, "machinations_area_of_effect_+%_final")
	s["DetonateDamageMorePct"] = p.Value(g.Level, "machinations_damage_+%_final")
	s["Speed"] = 1 / cast
	diagnostic(r, "calculated", source, "Детонация подрывает взведённые ловушки в порядке установки. Урон относится к группам ловушек.")
}

// Подрыв в ротации заменяет условие внешнего подрыва. Отдельный удар кнопке не назначается.
func (p *rotationPlan) prepareDetonate(r *calculation.Result) {
	h := &p.fight.hazards
	for _, g := range p.manual {
		if g.id != detonateID {
			continue
		}
		if !p.detonateArea(r, g.damage.Stats["DetonateAreaMorePct"]) {
			missing(r, "detonateTraps", "Для подрыва нужна включённая в ротацию группа броска ловушек.")
			continue
		}
		radius := g.damage.Stats["DetonateBaseRadius"] * areaScale(g.damage.Mods, 0, 0)
		r.Stats["DetonateRadiusMetres"] = radius
		h.manualDetonate = true
		if h.detonateDistance > radius+timeEpsilon {
			h.outOfRange = true
			assumption(r, "rotation.detonate", "Ловушки вне радиуса детонации. Ротация не расходует ману на подрыв.")
			continue
		}
		h.detonated = false
		assumption(r, "rotation.detonate", "Подрыв занимает время и расходует ману. Все взведённые ловушки находятся в зоне цели. Параметр скрытности ловушек действует на первый подрыв.")
	}
}

// Область действия не увеличивает урон по одиночной цели.
func (p *rotationPlan) detonateArea(r *calculation.Result, more float64) bool {
	found := false
	for _, g := range p.groups {
		if g.link == nil || g.automatic || g.bonus("ExpiryTrap") > 0 {
			continue
		}
		found = true
		area := g.damage.Stats["TrapAreaPct"]
		r.Stats[fmt.Sprintf("Group%dDetonatedAreaPct", g.index)] = (100+area)*(1+more/100) - 100
	}
	return found
}

func (f *fight) detonateReady() float64 {
	if f.hazards.outOfRange {
		return f.seconds
	}
	next := f.seconds
	for _, t := range f.hazards.pending {
		if t.armed < t.expires && t.group.bonus("ExpiryTrap") == 0 {
			next = min(next, t.armed)
		}
	}
	return next
}

func (f *fight) castDetonate(g *damageGroup) {
	h := &f.hazards
	end := min(f.seconds, f.now+g.attackTime())
	ambush := h.stealth || f.gems.night.stealth
	paid := f.pay(g)
	completed := f.now+g.attackTime() <= f.seconds+timeEpsilon
	f.until(end)
	if !paid || !completed || f.dead {
		return
	}
	g.uses++
	f.gems.add("DetonateUses", 1)
	h.batchAmbush = ambush
	h.stealth = false
	h.batchMore = g.damage.Stats["DetonateDamageMorePct"]
	if ambush {
		f.detonateAmbush(g)
	}
	h.detonated = true
	before := h.triggered
	f.checkTraps(true)
	f.gems.add("DetonatedTraps", float64(h.triggered-before))
	h.detonated = false
	h.batchAmbush = false
	h.batchMore = 0
}

// Один выход из скрытности расходует тьму один раз на всю серию.
// Коэффициент 2 % за единицу задан описанием Darkness в KeywordPopups.
func (f *fight) detonateAmbush(g *damageGroup) {
	v := &f.gems.night
	v.stealth = false
	amount := math.Floor(v.pool.current + timeEpsilon)
	if !v.eclipse {
		f.consumeDarkness(g, amount)
	}
	more := 2 * amount * (1 + v.bonus/100) * (1 + g.bonus("DarkAmbushMore")/100)
	h := &f.hazards
	h.batchMore = (100+h.batchMore)*(1+more/100) - 100
	f.gems.add("DetonateAmbushes", 1)
	f.gems.add("DetonateDarkness", amount)
}
