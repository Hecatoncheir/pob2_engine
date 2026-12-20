package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
)

// GameConstants и KeywordPopups клиента 27491293. Ширина измеряется
// в процентах максимума здоровья. Пересечение не усиливает бонус.
const (
	weaknessLimit     = 6
	weaknessStunExtra = 8
	weaknessGrowth    = 2
)

type swordWeakness struct {
	fixed, open, bleeding                                   bool
	count                                                   int
	maximum, life, top, width, applied, stuns, period, last float64
}

func (w *swordWeakness) setup(m build.Model, r *calculation.Result, groups []*damageGroup) {
	w.fixed = m.Config["openWeakness"].Value != ""
	w.open = m.Config["openWeakness"].Value == "true"
	for _, g := range groups {
		if g.series != nil && g.series.id == skewerAction {
			w.prepare(m, r)
			return
		}
	}
}

func (w *swordWeakness) prepare(m build.Model, r *calculation.Result) {
	w.maximum = configured(m, "enemyMaxLife", 0)
	w.life = configured(m, "enemyCurrentLife", w.maximum)
	w.bleeding = m.Config["enemyBleeding"].Value == "true"
	w.top = configured(m, "weaknessTopPct", 0)
	if rate := configured(m, "heavyStunEventRate", 0); rate > 0 {
		w.period = 1 / rate
	}
	if w.top > 0 && w.maximum <= 0 && !w.fixed {
		missing(r, "enemyMaxLife", "Для отслеживания зоны Пронзания задайте максимум здоровья противника.")
	}
	assumption(r, "sword.weakness", "Открытая уязвимость задаётся в условиях. Для расчёта по здоровью укажите верхнюю границу зоны и здоровье цели. Зоны считаются совмещёнными. Учитывается потеря здоровья от прямых ударов и заданное кровотечение.")
}

func (w *swordWeakness) size(now float64) float64 {
	if !w.bleeding {
		return w.width
	}
	return min(100, w.width+weaknessGrowth*(now-w.applied))
}

func (w *swordWeakness) active(now float64) bool {
	if w.fixed {
		return w.open
	}
	if w.count == 0 || w.maximum <= 0 || w.life <= 0 {
		return false
	}
	pct := 100 * w.life / w.maximum
	return pct <= w.top && pct >= w.top-w.size(now)
}

func (w *swordWeakness) hit(g *damageGroup, now float64) {
	if !w.fixed && w.top <= 0 {
		return
	}
	if !g.minion && g.actor == nil {
		g.damage.Target.OpenWeakness = w.active(now)
	}
	if w.maximum > 0 {
		w.life -= g.damage.DamageOnHit() * g.damage.ExpectedHits()
	}
}

func (w *swordWeakness) unlocked(now, stuns float64) bool {
	if w.count >= weaknessLimit {
		return false
	}
	return w.count == 0 || stuns > w.stuns || w.period > 0 && now+timeEpsilon >= w.last+w.period
}

func (f *fight) inflictWeakness(g *damageGroup) {
	w := &f.weakness
	if !w.unlocked(f.now, f.gains.stuns) {
		return
	}
	a := g.series
	width := a.part.Value(a.level, "apply_weakness_for_%_of_max_health_on_hit")
	if a.stunned {
		width += weaknessStunExtra
	}
	n := 1
	if g.basic.off.Stats != nil {
		n = 2
	}
	w.count = min(weaknessLimit, w.count+n)
	w.last, w.stuns = f.now, f.gains.stuns
	if width > w.size(f.now) || w.width == 0 {
		w.width, w.applied = width, f.now
	}
	s := f.gems.stats
	s["InflictedWeaknesses"] = float64(w.count)
	s["SkewerWeaknessPct"] = width
	s["SkewerWeaknessEndPct"] = w.size(f.seconds)
	if a.part.Has("light_stun_on_applied_open_weakness") && !f.gains.lightImmune && g.damage.Stats["CannotStun"] == 0 && g.damage.Stats["CanPin"] == 0 {
		f.gems.add("EnemyLightStuns", 1)
		f.meleeStunEnergy(g, 1, 0)
	}
}
