package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"math"
)

// Разные группы могут иметь разное время взведения и разные условия
// подрыва. Ожидание одной ловушки не блокирует соседние.
type placedTrap struct {
	group             *damageGroup
	armed, expires    float64
	manual, offTarget bool
}

func (f *fight) place(g *damageGroup) { f.placeTrap(g, false) }

func (f *fight) placeTrap(g *damageGroup, offTarget bool) {
	h := &f.hazards
	duration := g.damage.Mods.Resolve("TrapDetonationTime", nil)
	delay := max(duration.Apply(h.delay, modifier.Exact), g.bonus("HazardArmSeconds"))
	manual := h.manualDetonate || h.waitForFire || g.bonus("DetonatorOnly") > 0 && !h.detonated
	lifetime := h.lifetime
	if g.bonus("ExpiryTrap") > 0 {
		delay = max(g.bonus("HazardArmSeconds"), duration.Apply(g.bonus("DelayTrapMS")/1000, modifier.Exact))
		lifetime = 0
		manual = false
	}
	if !manual && delay <= 0 {
		f.triggerPlaced(g, offTarget)
		return
	}
	expires := math.Inf(1)
	if lifetime > 0 {
		expires = f.now + lifetime
	}
	f.makeTrapRoom(g)
	h.pending = append(h.pending, placedTrap{g, f.now + delay, expires, manual, offTarget})
}

func (f *fight) triggerPlaced(g *damageGroup, offTarget bool) {
	if offTarget {
		f.gems.add("TrapsOutsideTarget", 1)
		return
	}
	f.activate(g)
}

func (h *hazardState) trapBoundary(end float64) float64 {
	for _, trap := range h.pending {
		if !trap.manual {
			end = min(end, trap.armed)
		}
		end = min(end, trap.expires)
	}
	return end
}
func (f *fight) checkTraps(fire bool) {
	h := &f.hazards
	waiting := h.pending[:0]
	for _, trap := range h.pending {
		switch {
		case trap.expires <= f.now+timeEpsilon:
			h.expired++
		case f.steps >= eventLimit || trap.manual && !fire || trap.armed > f.now+timeEpsilon:
			waiting = append(waiting, trap)
			continue
		default:
			f.triggerPlaced(trap.group, trap.offTarget)
			if fire && !h.manualDetonate {
				h.fireDetonations++
			}
		}
		f.steps++
	}
	h.pending = waiting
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
