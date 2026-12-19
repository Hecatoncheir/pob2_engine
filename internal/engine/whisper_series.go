package engine

import (
	"cmp"
	"maps"
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

// Время действия и попадания храним независимо от сокращённого журнала интерфейса.
// На соседях возникает потеря здоровья, она не становится новым источником урона.
type whisperSeries struct {
	seconds, others, primary, linked float64
	events                           []whisperEvent
	sources                          map[combatKey]*whisperSource
}

type whisperEvent struct {
	at, until, share float64
	hit, chaos       float64
	rate, chaosRate  float64
}

type whisperSource struct {
	times                    []float64
	duration, poison, ignite float64
	chaosIgnite              bool
}

func newWhisperSeries(m build.Model, s map[string]float64, seconds, others float64) *whisperSeries {
	life := configured(m, "whispersLinkedLife", s["EnemyLife"])
	return &whisperSeries{
		seconds: seconds, others: others, primary: whisperPool(s["EnemyHitPool"]),
		linked: whisperPool(life), sources: make(map[combatKey]*whisperSource),
	}
}

func whisperPool(v float64) float64 {
	if v > 0 {
		return v
	}
	return math.Inf(1)
}

func (w *whisperSeries) link(at, until, share float64) {
	w.events = append(w.events, whisperEvent{at: at, until: until, share: share})
}

func (f *fight) shareWhispers(g *damageGroup) {
	w := f.whispers.series
	if w == nil {
		return
	}
	key := combatKey{g.index, g.id}
	src := w.sources[key]
	if src == nil {
		_, ignite := g.damage.IgniteWindow(0)
		src = &whisperSource{duration: g.damage.Stats["Duration"], poison: g.damage.PoisonHit().Seconds,
			ignite: ignite, chaosIgnite: g.damage.IgniteType() == "Chaos"}
		if g.burst != nil {
			src.poison = g.burst.Seconds
		}
		w.sources[key] = src
	}
	src.times = append(src.times, f.now)
	hits := g.damage.ExpectedHits()
	chaos := g.damage.ChaosOnHit() * hits
	if g.damage.Target.Shocked {
		chaos *= 1 + clientmeta.Ailments().ShockPct/100
	}
	w.events = append(w.events, whisperEvent{at: f.now, hit: g.damage.DamageOnHit() * hits, chaos: chaos})
}

// Сумма за бой уже учитывает предел ядов, сопротивления и выбор сильнейшего
// эффекта. Размещаем её только внутри объединения интервалов одного источника.
func (w *whisperSeries) effect(times []float64, duration, amount, chaos float64) {
	if amount <= 0 || len(times) == 0 {
		return
	}
	if duration <= 0 {
		duration = w.seconds
	}
	var windows []whisperEvent
	end, total := 0., 0.
	for _, at := range times {
		start := max(at, end)
		end = min(w.seconds, max(end, at+duration))
		if end > start {
			windows = append(windows, whisperEvent{at: start, until: end})
			total += end - start
		}
	}
	if total == 0 {
		return
	}
	rate := amount * w.seconds / total
	part := min(amount, max(0, chaos)) * w.seconds / total
	for _, v := range windows {
		w.events = append(w.events, whisperEvent{at: v.at, rate: rate, chaosRate: part}, whisperEvent{at: v.until, rate: -rate, chaosRate: -part})
	}
}

func (w *whisperSeries) effects(src *whisperSource, p damageProfile) {
	igniteChaos := 0.
	if src.chaosIgnite {
		igniteChaos = p.igniteDPS
	}
	w.effect(src.times, src.poison, p.poisonDPS, p.poisonDPS)
	w.effect(src.times, src.ignite, p.igniteDPS, igniteChaos)
	w.effect(src.times, src.duration, p.ongoing.Total()-p.poisonDPS-p.igniteDPS, p.ongoing.Chaos()-p.poisonDPS-igniteChaos)
}

type whisperLoss struct {
	now, until, share, rate, chaosRate float64
	primary, linked, hits, dots        float64
	stats                              map[string]float64
}

func (l *whisperLoss) transfer(amount, at float64) float64 {
	lost := min(l.linked, max(0, amount))
	if lost > 0 && lost >= l.linked {
		l.stats["WhispersLinkedDeathSeconds"] = at
	}
	l.linked -= lost
	return lost
}

func (l *whisperLoss) advance(to float64) {
	if l.primary <= 0 || to <= l.now {
		return
	}
	end := to
	if l.rate > 0 && l.rate*(to-l.now) >= l.primary {
		end = l.now + l.primary/l.rate
		l.stats["WhispersPrimaryDeathSeconds"] = end
		l.primary = 0
	} else {
		l.primary -= max(0, l.rate) * (end - l.now)
	}
	rate := l.chaosRate * l.share
	if rate > 0 && l.until > l.now {
		duration := min(end, l.until) - l.now
		l.dots += l.transfer(rate*duration, l.now+l.linked/rate)
	}
	l.now = to
}

func (l *whisperLoss) apply(e whisperEvent) {
	l.advance(e.at)
	if l.primary <= 0 {
		return
	}
	if e.until > 0 {
		l.until, l.share = e.until, e.share
	}
	l.rate += e.rate
	l.chaosRate += e.chaosRate
	if e.at < l.until {
		l.hits += l.transfer(e.chaos*l.share, e.at)
	}
	// Смертельное попадание участвует в передаче, последующие уже нет.
	l.primary -= e.hit
	if l.primary <= 0 {
		l.stats["WhispersPrimaryDeathSeconds"] = e.at
	}
}

func (w *whisperSeries) finish(profiles map[combatKey]damageProfile, s map[string]float64) {
	if w == nil {
		return
	}
	for _, key := range slices.SortedFunc(maps.Keys(w.sources), compareCombatKey) {
		w.effects(w.sources[key], profiles[key])
	}
	slices.SortStableFunc(w.events, func(a, b whisperEvent) int { return cmp.Compare(a.at, b.at) })
	l := whisperLoss{primary: w.primary, linked: w.linked, stats: s}
	for _, e := range w.events {
		l.apply(e)
	}
	l.advance(w.seconds)
	s["WhispersHitLifeLostPerOtherTarget"] = l.hits
	s["WhispersDotLifeLostPerOtherTarget"] = l.dots
	s["WhispersLifeLostPerOtherTarget"] = l.hits + l.dots
	s["WhispersLifeLostTotal"] = (l.hits + l.dots) * w.others
	if l.linked <= 0 {
		s["WhispersLinkedDeaths"] = w.others
	}
}
