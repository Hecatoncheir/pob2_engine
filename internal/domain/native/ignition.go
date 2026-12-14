package native

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

// FireAttempt хранит горючесть непосредственно перед попаданием.
type FireAttempt struct {
	At, Prior float64
}

// Произведение вероятностей, что ни одна активная попытка не удалась.
// Гарантированные поджоги учитываем отдельно, чтобы можно было удалить
// истёкший эффект без деления на ноль.
type misses struct {
	log     float64
	certain int
}

func (m *misses) update(chance, n float64) {
	if chance >= 1 {
		if n > 0 {
			m.certain++
		} else {
			m.certain--
		}
		return
	}
	m.log += n * math.Log1p(-chance)
}

func (m misses) probability() float64 {
	if m.certain > 0 {
		return 1
	}
	return max(0, -math.Expm1(m.log))
}

type burnWindow struct {
	any, critical        misses
	time, active, strong float64
}

func (w *burnWindow) advance(t float64) {
	dt := t - w.time
	w.active += dt * w.any.probability()
	w.strong += dt * w.critical.probability()
	w.time = t
}

// Скользящее окно одной серии равноценных импульсов. В пересечении
// поджогов действует сильнейший. Задержка до первого попадания урона не даёт.
func (d SkillDamage) PulseIgnite(hits []FireAttempt, seconds float64) (dps, active float64) {
	data := clientmeta.Ailments()
	a := d.effect("Ignite", d.Stats["FireAverage"], data.IgniteSeconds, data.FlammabilityStep)
	if a.seconds <= 0 || seconds <= 0 {
		return 0, 0
	}
	var window burnWindow
	update := func(h FireAttempt, sign float64) {
		d.PriorFlammability = &h.Prior
		crit := d.Stats["CritChance"] / 100
		pc := d.chance("Ignite", a.critical, data.FlammabilityStep) * crit * d.hitProbability()
		pn := d.chance("Ignite", a.normal, data.FlammabilityStep) * (1 - crit) * d.hitProbability()
		window.any.update(pn+pc, sign*d.applicationRate(1))
		window.critical.update(pc, sign*d.applicationRate(1))
	}
	oldest := 0
	advance := func(to float64) {
		for oldest < len(hits) && hits[oldest].At+a.seconds <= to {
			window.advance(hits[oldest].At + a.seconds)
			update(hits[oldest], -1)
			oldest++
		}
		window.advance(to)
	}
	for _, h := range hits {
		if h.At >= seconds {
			break
		}
		advance(h.At)
		update(h, 1)
	}
	advance(seconds)
	value := rules.Number("ailment_dps", a.normal, a.critical, window.active/seconds, window.strong/seconds, a.magnitude, data.IgnitePct, d.mitigation("Fire", false))
	return value, window.active
}
