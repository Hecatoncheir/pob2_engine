package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
	"maps"
	"math"
	"slices"
)

type activeBlade struct {
	source                 *bladeSource
	end, next, until, cold float64
}
type bladeField struct {
	sources     []*bladeSource
	active      []activeBlade
	reactions   []*grantedClock
	frenzySpent float64
}

func (b *bladeField) boundary(t float64) float64 {
	for _, v := range b.active {
		if v.next <= v.until+timeEpsilon {
			t = min(t, v.next)
		}
	}
	return t
}
func (b *bladeField) pulse(f *fight) {
	for i := range b.active {
		q := &b.active[i]
		if q.next > f.now+timeEpsilon || q.next > q.until+timeEpsilon {
			continue
		}
		v := q.source
		q.next += v.interval
		v.beam.bladeCold = q.cold
		f.extraStrike(v.beam, 1)
		f.gems.add("BladeRays", float64(v.rays))
	}
}
func (b *bladeField) plant(v *bladeSource, now, cold float64) {
	b.active = slices.DeleteFunc(b.active, func(p activeBlade) bool { return p.end <= now })
	if len(b.active) >= v.limit {
		b.active = b.active[len(b.active)-v.limit+1:]
	}
	end := now + v.duration
	at := now + v.delay
	b.active = append(b.active, activeBlade{source: v, end: end, next: at + v.interval, until: min(end, at+v.charged), cold: cold})
}
func (b *bladeField) meleeFactor(g *damageGroup, now float64) float64 {
	if len(b.active) == 0 || g.bladeBeam || !clientmeta.HasTag(g.id, "Melee") {
		return 1
	}
	best := 0.
	for _, src := range b.sources {
		if src.bonus > 0 && src.inReach {
			best = max(best, b.aura(src, now))
		}
	}
	return 1 + best/100
}
func (b *bladeField) aura(src *bladeSource, now float64) float64 {
	n := 0
	for _, p := range b.active {
		if p.source == src && p.end > now {
			n++
		}
	}
	return float64(min(n, 5)) * src.bonus
}

func (f *fight) createPillars(g *damageGroup, factor float64) {
	v := g.pillar
	if v == nil {
		return
	}
	cold := f.bladeCharge(g)
	if !v.automatic && !v.explosion {
		g.bladeCold = cold
		hits := 1
		if g.series.id == rainSteelAction {
			hits = v.contact
		}
		for range hits {
			f.strikeOnce(g, factor)
		}
		g.bladeCold = 0
	}
	v.impact.bladeCold = cold
	for range v.contact {
		f.extraStrike(v.impact, factor)
	}
	v.impact.bladeCold = 0
	for range v.count {
		f.gems.pillars.plant(v, f.now, cold)
	}
	f.gems.add("BuriedBladesCreated", float64(v.count))
}

func (f *fight) bladeCharge(g *damageGroup) float64 {
	cost := g.bonus("BladeFrenzy")
	if cost <= 0 || f.charges.pools[frenzy].current < cost || f.charges.consume(g, frenzy, cost) == 0 {
		return 0
	}
	duration := g.bonus("BladeGroundDuration") / 1000
	radius := g.bonus("BladeGroundRadius") / 10
	growth := min(g.bonus("BladeGrowthLimit"), duration*g.bonus("BladeGrowthRate"))
	f.gems.add("BladeColdUses", 1)
	f.gems.stats["BladeChillRadius"] = radius
	f.gems.stats["BladeChillMaximumRadius"] = radius * (1 + growth/100)
	f.gems.stats["BladeChillUntil"] = f.now + duration
	f.gains.chilled.start(f.now, f.seconds, duration*1000, 1)
	return g.bonus("BladeGainCold")
}

func (g *damageGroup) chillyBlade(d native.SkillDamage) native.SkillDamage {
	if g.bladeCold <= 0 {
		return d
	}
	delta := d.Stats["AverageDamage"] * g.bladeCold / 100
	d.Stats = maps.Clone(d.Stats)
	d.Stats["AverageDamage"] += delta
	d.Stats["ColdAverage"] += delta
	g.support.procs.extra[1] += delta
	return d
}

func (f *fight) bladeTriggers(g *damageGroup) {
	if v := g.pillar; v != nil && v.explosion {
		v.attempt(f)
	}
	b := &f.gems.pillars
	if len(b.reactions) == 0 || g.damage.ExpectedHits() <= 0 {
		return
	}
	b.react(f, g)
}

func (b *bladeField) react(f *fight, g *damageGroup) {
	spent := f.charges.pools[frenzy].spent
	for _, v := range b.reactions {
		if v.part.id == blackguardAction && clientmeta.HasTag(g.id, "Slam") {
			v.trigger(f)
		}
		if v.part.id == frenzyPillarAction && spent > b.frenzySpent && clientmeta.HasTag(g.id, "Attack") {
			v.trigger(f)
		}
	}
	b.frenzySpent = spent
}
func (v *bladeSource) attempt(f *fight) {
	if v.ready > f.now+timeEpsilon {
		return
	}
	chance := min(100, v.owner.bonus("BladeOnHit")) / 100
	if v.proc.take(chance*v.owner.damage.ExpectedHits()) < 1 {
		return
	}
	v.ready = f.now + math.Max(0, v.owner.bonus("BladeInterval")/1000)
	f.createPillars(v.owner, 1)
}
