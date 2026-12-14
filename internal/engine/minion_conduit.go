package engine

import (
	"math"
	"sort"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
)

// Для каждого отрезка между расходами маны и сменой скорости восстановления
// храним границы действия усиления. Ровно на пороге мощь уже не действует.
type presenceWindow struct {
	from, to float64
	openEnd  bool
}

type presenceTimeline struct {
	threshold float64
	windows   []presenceWindow
}

func (p *rotationPlan) preparePresence(m build.Model, r *calculation.Result) {
	if m.Config["minionsInPresence"].Value != "true" {
		return
	}
	low, ok := r.Stats["LowManaThreshold"]
	if !ok {
		missing(r, "config.minionsInPresence", "Для передачи Нечестивой мощи нужен пассивный узел, зависящий от запаса маны.")
		return
	}
	if p.fight.mana.cap <= low {
		return
	}
	timeline := &presenceTimeline{threshold: low}
	p.fight.mana.presence = timeline
	for _, g := range p.groups {
		if g.minion {
			g.presence = timeline
		}
	}
	assumption(r, "tree.conduit.allies", "Приспешники остаются рядом с героем. Дополнительный урон хаосом учитывается до защиты цели для обычных и командных попаданий. Урон других игроков и облаков не учитывается.")
}

func (p *presenceTimeline) record(from, to, mana, speed float64) {
	end := mana + (to-from)*speed
	if max(mana, end) <= p.threshold {
		return
	}
	w := presenceWindow{from: from, to: to}
	if mana <= p.threshold {
		w.from = from + (p.threshold-mana)/speed
	}
	if end <= p.threshold {
		w.to = from + (p.threshold-mana)/speed
		w.openEnd = true
	}
	p.windows = append(p.windows, w)
}

func (p *presenceTimeline) between(from, to float64) []presenceWindow {
	i := sort.Search(len(p.windows), func(i int) bool { return p.windows[i].to >= from })
	j := sort.Search(len(p.windows), func(i int) bool { return p.windows[i].from > to })
	return p.windows[i:j]
}

func (p *presenceTimeline) duration(from, to float64) float64 {
	var total float64
	for _, w := range p.between(from, to) {
		total += min(to, w.to) - max(from, w.from)
	}
	return total
}

// На стыке двух действий удар вызывается до оплаты следующего.
// Новое окно поэтому всегда начинается после левой границы.
func (w presenceWindow) contains(at float64) bool {
	return at > w.from && (at < w.to || at == w.to && !w.openEnd)
}

func (p *presenceTimeline) count(w summonWindow, rate float64) float64 {
	var total float64
	for _, v := range p.between(w.start, w.start+w.hits/rate) {
		before := max(0, math.Floor((v.from-w.start)*rate+1e-9))
		n := (v.to - w.start) * rate
		last := math.Floor(n + 1e-9)
		if v.openEnd {
			last = math.Ceil(n-1e-9) - 1
		}
		total += max(0, min(last, w.hits)-before)
	}
	return total
}

func (d *minionDamage) commandChaos(g *damageGroup, at, weight float64) {
	if g.presence == nil {
		return
	}
	for _, w := range g.presence.between(at, at) {
		if w.contains(at) {
			d.gainChaos(g, weight)
			return
		}
	}
}

func (d *minionDamage) gainChaos(g *damageGroup, weight float64) {
	t := g.damage.Target
	pct, ok := g.damage.Stats["ConduitGainPct"]
	if !ok {
		pct = 30
	}
	amount := g.damage.Stats["MinionAverageDamage"] * (pct / 100) * weight * max(0, 1-t.Resist["Chaos"]/100)
	d.hits += amount
	d.chaos += amount
	d.bonus += amount * t.BreakTakenPct("Chaos") / 100
}
