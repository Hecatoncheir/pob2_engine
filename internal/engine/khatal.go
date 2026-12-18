package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"maps"
)

// KeywordPopups, KhatalsRejuvenation, клиент 27398086.
const khatalLimit = 8
const khatalLifetime = 10
const khatalBonus = 5

type khatalClock struct {
	ends      []float64
	timers    []khatalTimer
	pending   bool
	collectAt float64
}
type khatalTimer struct {
	g               *damageGroup
	base, increased float64
}

func (k *khatalClock) register(groups []*damageGroup) {
	for _, g := range groups {
		cd := g.damage.Stats["Cooldown"]
		if cd <= 0 || g.minion {
			continue
		}
		g.damage.Stats = maps.Clone(g.damage.Stats)
		k.timers = append(k.timers, khatalTimer{g, cd, cooldownBase(g)})
	}
}

func cooldownBase(g *damageGroup) float64 {
	scope := modifier.Scope{"trap": g.damage.Stats["TrapThrow"] > 0}
	return max(1, 100+g.damage.Mods.Resolve("CooldownRecovery", scope).Increased)
}

func (k *khatalClock) boundary(stop float64) float64 {
	if k.pending {
		stop = min(stop, k.collectAt)
	}
	if len(k.ends) > 0 {
		stop = min(stop, k.ends[0])
	}
	return stop
}

func (k *khatalClock) grant(now float64, n int, s map[string]float64) {
	s["KhatalPickups"] += float64(n)
	for range min(khatalLimit, n) {
		if len(k.ends) == khatalLimit {
			k.ends = k.ends[1:]
		}
		k.ends = append(k.ends, now+khatalLifetime)
	}
	s["KhatalPeak"] = max(s["KhatalPeak"], float64(len(k.ends)))
	k.adjust(now, s)
}

func (k *khatalClock) expire(now float64, s map[string]float64) {
	if len(k.ends) == 0 || k.ends[0] > now+timeEpsilon {
		return
	}
	for len(k.ends) > 0 && k.ends[0] <= now+timeEpsilon {
		k.ends = k.ends[1:]
	}
	k.adjust(now, s)
}

func (k *khatalClock) adjust(now float64, s map[string]float64) {
	bonus := float64(len(k.ends) * khatalBonus)
	s["KhatalCooldownPct"] = bonus
	for _, timer := range k.timers {
		timer.apply(now, bonus)
	}
}

func (t khatalTimer) apply(now, bonus float64) {
	g := t.g
	s := g.damage.Stats
	next := t.base * t.increased / (t.increased + bonus)
	ratio := next / s["Cooldown"]
	if stock := g.cooldownStock(); stock != nil {
		stock.refill(now, s)
		if stock.stock < int(s["StoredUses"]) {
			stock.next = scaleRemaining(now, stock.next, ratio)
		}
	}
	// Удержание, задержка удара и срок жизни подношения не являются перезарядкой.
	if g.ready <= now+s["Cooldown"]+timeEpsilon && g.offering == nil {
		g.ready = scaleRemaining(now, g.ready, ratio)
	}
	s["Cooldown"] = next
}

func scaleRemaining(now, ready, ratio float64) float64 {
	if ready <= now {
		return ready
	}
	return now + (ready-now)*ratio
}

// Пока герой свободен, подбор и истечение могут изменить ближайший момент применения.
func (f *fight) nextCooldownEvent(at float64) float64 {
	if queue := f.remnants.pending; len(queue) > 0 {
		at = min(at, queue[0])
	}
	if queue := f.scrap.pending; len(queue) > 0 {
		at = min(at, queue[0].at)
	}
	return min(at, f.now+max(timeEpsilon, f.nextStep(at)))
}
