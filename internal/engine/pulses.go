package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

type pulsePlan struct {
	effigy                    *effigyPlan
	interval, delay, duration float64
	limit                     int
}
type pulseStream struct {
	selfFactor      float64
	expire          bool
	crystal         *crystalPlan
	start           float64
	volley          int
	drill           bool
	count           int
	group           *damageGroup
	at, end, factor float64
}

func (g *damageGroup) preparePulses(m build.Model, r *calculation.Result) {
	event, ok := rules.Periodic(g.id)
	if !ok || g.variant > 1 {
		return
	}
	stats, err := event.Parameters()
	if err != nil {
		warn(r, "rotation.pulses", err.Error())
		return
	}
	plan := &pulsePlan{
		interval: rules.Number("pulse_interval", stats[event.Period], stats[event.Minimum]),
		delay:    stats[event.Delay] / 1000,
		limit:    int(stats[event.Limit]),
	}
	if event.Contact {
		plan.duration = configured(m, "projectileContactSeconds", 1)
		assumption(r, "rotation.pulses", "Каждый снаряд поражает одну цель, пока она находится в области разрядов. Время задаётся в условиях, по умолчанию одна секунда.")
	} else {
		plan.duration = g.damage.Mods.Resolve("SkillDuration", nil).Apply(stats[event.Duration]/1000, modifier.Exact)
		assumption(r, "rotation.pulses", "Оценка для неподвижной цели. Все падения в области считаются попаданиями, без насыщений. Учтены задержка падения и предел активных областей.")
	}
	g.pulses = plan
}

// Оплата происходит при применении. На правой границе длительности
// попадания уже нет. Попадание точно на границе боя засчитывается.
func (f *fight) beginPulses(g *damageGroup, factor float64) {
	f.exposure.start(g, f.now)
	p := g.pulses
	if p.duration <= 0 || p.interval <= 0 {
		return
	}
	start := f.now + p.delay
	if p.effigy != nil {
		g.ready = f.now + f.totemDuration(g, p.duration)
		f.replaceStreams(g, f.now)
		stream := pulseStream{group: g, start: f.now, at: start, end: g.ready, factor: factor}
		if stream.pending(f.seconds) {
			f.pulses = append(f.pulses, stream)
		}
		return
	}
	f.replaceStreams(g, start)
	stream := pulseStream{group: g, at: start, end: start + p.duration, factor: factor}
	if p.delay == 0 {
		stream.at += p.interval
		f.strikeOnce(g, factor)
	}
	if stream.pending(f.seconds) {
		f.pulses = append(f.pulses, stream)
	}
}

func (f *fight) replaceStreams(g *damageGroup, start float64) {
	if g.pulses.limit <= 0 {
		return
	}
	count := 0
	for i := len(f.pulses) - 1; i >= 0; i-- {
		p := &f.pulses[i]
		if p.group.id != g.id || p.end <= start {
			continue
		}
		count++
		if count >= g.pulses.limit {
			p.end = start
		}
	}
}
func (p pulseStream) pending(seconds float64) bool {
	if p.crystal != nil && p.crystal.cry {
		return p.count > 0
	}
	return (p.count > 0 || p.at < p.end-1e-9) && p.at <= seconds+1e-9
}
func (f *fight) nextPulse(limit float64) float64 {
	for _, p := range f.pulses {
		limit = min(limit, p.at)
	}
	return limit
}
func (f *fight) processPulses() {
	if len(f.pulses) == 0 {
		return
	}
	// Сначала обновляем очередь. Попадание может запустить следующее умение.
	var due []pulseStream
	rest := f.pulses[:0]
	for _, p := range f.pulses {
		if !p.pending(f.seconds) {
			continue
		}
		if p.at <= f.now+1e-9 {
			due = append(due, p)
			if p.count > 0 {
				continue
			}
			if e := p.group.pulses.effigy; e != nil {
				p.nextVolley(e)
			} else {
				p.at += p.group.pulses.interval
			}
		}
		if p.pending(f.seconds) {
			rest = append(rest, p)
		}
	}
	f.pulses = rest
	for _, p := range due {
		f.deliver(p)
	}
}

func (f *fight) deliver(p pulseStream) {
	if p.crystal != nil {
		if p.expire || !p.crystal.breakIce(f, p) {
			return
		}
		p.group.explodingIce = true
		defer func() { p.group.explodingIce = false }()
	}
	if p.group.pulses != nil && p.group.pulses.effigy != nil {
		f.volley(p, p.group.pulses.effigy)
		return
	}
	f.pulseHits(p)
}

func (f *fight) pulseHits(p pulseStream) {
	for range max(1, p.count) {
		if f.steps >= eventLimit {
			return
		}
		f.steps++
		if p.drill {
			f.drillContact(p.group, p.factor)
			continue
		}
		f.strikeOnce(p.group, p.factor)
	}
}
