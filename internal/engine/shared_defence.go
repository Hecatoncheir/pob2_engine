package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
)

type sharedDefence struct {
	series         defenceSeries
	stats          map[string]float64
	next, interval float64
	hits           int
}

func (f *fight) startDefence(m build.Model, r *calculation.Result) {
	s := r.Stats
	interval := configured(m, "incomingInterval", 0)
	_, known := s["EstimatedHitTaken"]
	if !known || interval < .1 || interval > 120 || s["LifeUnreserved"] <= 0 || s["ReferencePhysicalHit"] > 0 {
		return
	}
	p := initialDefenceSeries(m, s)
	p.shared = true
	p.sorcery = configured(m, "baseWard", 0)
	p.companion = configured(m, "companionLife", 0)
	f.defence = &sharedDefence{series: p, stats: s, interval: interval, next: interval}
	s["SharedDefence"] = 1
	s["RotationSeconds"] = f.seconds
	assumption(r, "defence.series", "Прошедшие удары, затраты и восстановление используют общие запасы. Защита взята на начало боя. При гибели героя новые действия прекращаются. Для уже наложенных эффектов используется исходное окно расчёта.")
}

func (f *fight) defenceBoundary(at float64) float64 {
	d := f.defence
	if d == nil {
		return at
	}
	if len(d.series.phased) > 0 {
		at = min(at, d.series.phased[0].at)
	}
	return min(at, d.next)
}

// Запас ротации исключает последнюю единицу жизни, которую нельзя потратить на умение.
func (f *fight) receiveDefence() {
	d := f.defence
	if d == nil {
		return
	}
	p, s := &d.series, d.stats
	p.life, p.mana = f.life.current+1, f.mana.current
	p.recover(f.now, s)
	if p.life > 0 && f.now+1e-9 >= d.next {
		d.hits++
		p.take(s)
		d.next = float64(d.hits+1) * d.interval
		s["DefenceHits"] = float64(d.hits)
		s["IncomingHits"] = float64(d.hits)
	}
	s["IncomingManaLost"] += max(0, f.mana.current-p.mana)
	s["IncomingLifeLost"] += max(0, f.life.current+1-p.life)
	f.mana.current, f.life.current = p.mana, max(0, p.life-1)
	if p.life <= 0 {
		f.dead = true
		s["DefenceDeathSeconds"] = f.now
		s["CharacterDeathPct"] = 100
	}
}

func (f *fight) finishDefence(s map[string]float64) {
	if f.defence == nil {
		return
	}
	p := f.defence.series
	if f.dead {
		s["RotationLifeRemaining"] = 0
	}
	s["DefenceLifeLeft"] = s["RotationLifeRemaining"]
	s["DefenceManaLeft"] = s["RotationManaRemaining"]
	s["DefenceShieldLeft"], s["RotationShieldRemaining"] = p.shield, p.shield
	if s["MaxRunicWard"] > 0 {
		s["DefenceWardLeft"], s["WardSpent"] = p.ward, p.wardSpent
	}
	if p.intercepted > 0 {
		s["ShadeIntercepted"] = p.intercepted
	}
}
