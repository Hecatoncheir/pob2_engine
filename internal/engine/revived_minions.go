package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type minionPack struct {
	group            *damageGroup
	count, dead      int
	life, rate, next float64
	windows          []minionWindow
}

type minionWindow struct{ from, to, recent float64 }

func (p *minionPack) setRecent(m build.Model) {
	recent := 0.
	if m.Config["minionsRevivedRecently"].Value == "true" {
		recent = max(0, 4-configured(m, "revivedSecondsAgo", 0))
	}
	for range p.count {
		p.windows = append(p.windows, minionWindow{0, math.Inf(1), recent})
	}
	p.scheduleFrost(0)
}

func (p *minionPack) change(now float64, n int) {
	p.dead += n
	for i := len(p.windows) - 1; i >= 0 && n > 0; i-- {
		if p.windows[i].to <= now {
			continue
		}
		p.windows[i].to = now
		n--
	}
	for range -n {
		p.windows = append(p.windows, minionWindow{now, math.Inf(1), now + 4})
	}
	p.scheduleFrost(now)
}
func (p *minionPack) scheduleFrost(now float64) {
	p.next = 0
	if p.rate <= 0 || p.group.bonus("RevivalCold") == 0 {
		return
	}
	for _, w := range p.windows {
		if w.to <= now || w.recent <= now {
			continue
		}
		next := w.from + (math.Floor((now-w.from)*p.rate+timeEpsilon)+1)/p.rate
		if next <= p.group.aliveUntil(w.recent)+timeEpsilon && (p.next == 0 || p.next > next) {
			p.next = next
		}
	}
}
func (p *minionPack) coldHit() float64 {
	g := p.group
	return g.damage.Stats["MinionAverageDamage"] * (g.bonus("RevivalConversion") + g.bonus("RevivalCold")) / 100
}
func (p *minionPack) freezeHit(f *fight) {
	if p.next == 0 || p.next > f.now+timeEpsilon {
		return
	}
	at := p.next
	p.scheduleFrost(f.now)
	d := native.SkillDamage{Target: p.group.damage.Target, Stats: map[string]float64{"ColdAverage": p.coldHit(), "HitChance": 100, "FreezeMultiplier": 1 + p.group.bonus("RevivalFreeze")/100}}
	d.Target.HitsPerUse = 1
	for _, w := range p.windows {
		if w.from >= at || w.to <= at || w.recent+timeEpsilon < at {
			continue
		}
		if n := (at - w.from) * p.rate; math.Abs(n-math.Round(n)) > timeEpsilon {
			continue
		}
		f.gems.add("RevivedColdHits", 1)
		if f.frost.hit(d, at, f.seconds) {
			f.gems.add("RevivedFreezes", 1)
			f.chargedGround(f.now)
		}
	}
}
func (p *minionPack) report(s map[string]float64, prefix string, seconds float64) {
	seconds = p.group.aliveUntil(seconds)
	alive, cold := 0., 0.
	for _, w := range p.windows {
		until := min(w.to, seconds)
		alive += max(0, until-w.from)
		cold += max(0, min(until, w.recent)-w.from)
	}
	s[prefix+"MinionActiveSeconds"] = alive / float64(max(1, p.count))
	s[prefix+"RecentlyRevivedSeconds"] = cold
	s[prefix+"RevivalColdHit"] = p.coldHit()
}

func (p *minionPack) damage(g *damageGroup, seconds, end, replaced float64) minionDamage {
	var d minionDamage
	rate := max(0, p.rate-replaced/end/float64(max(1, p.count))) / seconds
	for _, w := range p.windows {
		until := min(end, w.to)
		if until <= w.from {
			continue
		}
		g.intervals(w.from, until, func(t native.Target, from, to float64) {
			span := to - from + g.lastGaspBonus(from, to)
			cold := max(0, min(to, w.recent)-from)
			weight := rate * g.offeringWeight(from, to)
			count := span - cold*min(1, g.bonus("RevivalConversion")/100)
			d.add(t, g.minionHit(t, 1)*count*weight, 0)
			extra := p.coldHit() * cold * weight * max(0, 1-t.Resist["Cold"]/100)
			d.hits += extra
			d.cold += extra
			d.bonus += extra * t.BreakTakenPct("Cold") / 100
			if g.presence != nil {
				d.gainChaos(g, g.presence.duration(from, to)*rate)
			}
		})
	}
	return d
}
