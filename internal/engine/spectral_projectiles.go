package engine

import "github.com/Hecatoncheir/pob2_engine/internal/calculation"

// Одна атака сохраняет один снаряд независимо от числа целей и попаданий.
// После начала залпа новые выстрелы накапливаются для следующей серии.
type spectralShot struct {
	factor  float64
	charged bool
}

type spectralVolley struct {
	normal, spectral, wait, interval float64
	limit                            int
	waiting, launched                []spectralShot
	expires, next                    float64
	firing, charged                  bool
	stored, fired, skipped           int
}

func (p *rotationPlan) prepareSpectral(r *calculation.Result) {
	for _, g := range p.manual {
		if g.bonus("SpectralShot") == 0 {
			continue
		}
		g.spectral = &spectralVolley{
			limit:    int(g.bonus("SpectralLimit")),
			wait:     g.bonus("SpectralWaitMS") / 1000,
			interval: g.bonus("SpectralIntervalMS") / 1000,
			normal:   max(0, 1+g.bonus("OrdinaryDamagePct")/100),
			spectral: max(0, 1+g.bonus("SpectralDamagePct")/100),
		}
		p.fight.spectral = append(p.fight.spectral, g)
		assumption(r, "support.spectral", "Одна атака создаёт один призрачный снаряд. Полная очередь не продлевает ожидание. Учитываются выстрелы до конца боя по той же цели. Усиление зарядом сохраняется от исходной атаки.")
	}
}

func (f *fight) strike(g *damageGroup, factor float64) {
	if g.damage.Stats["BreachReturn"] > 0 {
		f.scheduleReturn(g, factor)
	}
	if f.copyShot(g, factor) {
		return
	}
	v := g.spectral
	if v == nil || g.automatic {
		f.deliverAttack(g, factor)
		return
	}
	v.charged = false
	f.deliverAttack(g, factor*v.normal)
	v.store(f.now, spectralShot{factor * v.spectral, v.charged})
}

func (v *spectralVolley) store(now float64, shot spectralShot) {
	if len(v.waiting)+len(v.launched) >= v.limit {
		v.skipped++
		return
	}
	v.waiting = append(v.waiting, shot)
	v.stored++
	v.expires = now + v.wait
}

func (v *spectralVolley) boundary(end float64) float64 {
	if len(v.launched) > 0 {
		return min(end, v.next)
	}
	if len(v.waiting) > 0 {
		return min(end, max(v.expires, v.next))
	}
	return end
}

func (f *fight) spectralBoundary(end float64) float64 {
	for _, g := range f.spectral {
		end = g.spectral.boundary(end)
	}
	return end
}

func (v *spectralVolley) pop(now float64) (spectralShot, bool) {
	if now+timeEpsilon < v.next {
		return spectralShot{}, false
	}
	if len(v.launched) == 0 {
		if len(v.waiting) == 0 || now+timeEpsilon < v.expires {
			return spectralShot{}, false
		}
		v.launched, v.waiting = v.waiting, nil
	}
	shot := v.launched[0]
	v.launched = v.launched[1:]
	v.next = now + v.interval
	v.fired++
	return shot, true
}

func (f *fight) launchSpectral() {
	for _, g := range f.spectral {
		v := g.spectral
		shot, ok := v.pop(f.now)
		if !ok {
			continue
		}
		primed := f.charges.primed
		f.charges.primed = false
		v.firing, v.charged = true, shot.charged
		f.deliverAttack(g, shot.factor)
		v.firing = false
		f.charges.primed = primed
	}
}

// Трату заряда определяет исходное копьё, даже если на момент
// призрачного выстрела число доступных зарядов изменилось.
func (f *fight) chargeSpear(g *damageGroup) bool {
	v := g.spectral
	if v != nil && v.firing {
		return v.charged
	}
	charged := f.charges.pools[frenzy].current >= 1 && f.charges.consume(g, frenzy, 1) > 0
	if v != nil {
		v.charged = charged
	}
	return charged
}

func (v *spectralVolley) report(s map[string]float64, prefix string) {
	if v == nil {
		return
	}
	s[prefix+"SpectralStored"] = float64(v.stored)
	s[prefix+"SpectralFired"] = float64(v.fired)
	s[prefix+"SpectralPending"] = float64(v.stored - v.fired)
	s[prefix+"SpectralSkipped"] = float64(v.skipped)
	s[prefix+"SpectralLimit"] = float64(v.limit)
	s[prefix+"SpectralWaitSeconds"] = v.wait
	s[prefix+"SpectralIntervalSeconds"] = v.interval
}
