package engine

import (
	"cmp"
	"slices"
)

// Нечестивая мощь из разных источников не суммируется. Личные окна
// приспешника объединяются с общими только после расчёта расходов маны.
func (a *specialAttack) commandMight(f *fight) {
	if ms := a.group.bonus("CommandOwnerMightMS"); ms > 0 {
		t := &f.gems
		t.add("CommandMightUses", 1)
		t.mightUntil = max(t.mightUntil, f.now+ms/1000)
	}
	if ms := a.group.bonus("CommandMinionMightMS"); ms > 0 {
		a.might = append(a.might, presenceWindow{from: f.now, to: f.now + ms/1000, openEnd: true})
	}
}

func (a *specialAttack) mergeMight(s map[string]float64, seconds float64) {
	if len(a.might) == 0 {
		return
	}
	g := a.group
	windows := slices.Clone(a.might)
	if g.presence != nil {
		windows = append(windows, g.presence.windows...)
	}
	g.presence = unionPresence(windows)
	s["MinionMightSeconds"] += g.presence.duration(0, g.aliveUntil(seconds))
}

func unionPresence(windows []presenceWindow) *presenceTimeline {
	slices.SortFunc(windows, func(a, b presenceWindow) int { return cmp.Compare(a.from, b.from) })
	out := windows[:0]
	for _, w := range windows {
		if len(out) == 0 || out[len(out)-1].to < w.from {
			out = append(out, w)
			continue
		}
		prev := &out[len(out)-1]
		if w.to > prev.to {
			prev.to, prev.openEnd = w.to, w.openEnd
		} else if w.to == prev.to {
			prev.openEnd = prev.openEnd && w.openEnd
		}
	}
	return &presenceTimeline{windows: out}
}
