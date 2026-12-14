package engine

import "math"

// Момент взведения не равен моменту оплаты броска. Ожидающие ловушки
// упорядочены по окончанию броска, срок и задержка общие для ротации.
type placedTrap struct {
	group          *damageGroup
	armed, expires float64
}

func (f *fight) place(g *damageGroup) {
	h := &f.hazards
	if !h.waitForFire && h.delay == 0 {
		f.activate(g)
		return
	}
	expires := math.Inf(1)
	if h.lifetime > 0 {
		expires = f.now + h.lifetime
	}
	h.pending = append(h.pending, placedTrap{g, f.now + h.delay, expires})
}

func (h *hazardState) trapBoundary(end float64) float64 {
	if len(h.pending) == 0 {
		return end
	}
	first := h.pending[0]
	if !h.waitForFire {
		end = min(end, first.armed)
	}
	return min(end, first.expires)
}

func (f *fight) checkTraps(fire bool) {
	h := &f.hazards
	for len(h.pending) > 0 && f.steps < eventLimit {
		trap := h.pending[0]
		if trap.expires <= f.now+1e-9 {
			h.expired++
		} else {
			if (h.waitForFire && !fire) || trap.armed > f.now+1e-9 {
				break
			}
			f.activate(trap.group)
			if fire {
				h.fireDetonations++
			}
		}
		h.pending = h.pending[1:]
		f.steps++
	}
}

func (f *fight) detonate() {
	f.explodeClouds()
	h := &f.hazards
	h.detonated = true
	f.checkTraps(true)
	h.detonated = false
}

// Вероятность хотя бы одного ещё действующего поджога от других групп.
// Принудительный поджог в условиях имеет приоритет.
type burnWindow struct{ expires, chance float64 }

func (h *hazardState) ignition(now float64) float64 {
	if h.ignited {
		return 1
	}
	remaining := h.burns[:0]
	none := 1.0
	for _, b := range h.burns {
		if b.expires > now+1e-9 {
			remaining = append(remaining, b)
			none *= 1 - b.chance
		}
	}
	h.burns = remaining
	return 1 - none
}
