package engine

import (
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

type lodgedLance struct {
	g                           *damageGroup
	next, interval, end, factor float64
	charged                     bool
}

func (b *battleTerrain) boundary(limit float64) float64 {
	for _, l := range b.lances {
		limit = min(limit, l.next, l.end)
	}
	return limit
}
func (f *fight) lodgeLance(g *damageGroup, a *attackSeries, factor float64) {
	p := a.part
	q := a.terrain
	if q.spent > 0 {
		p = a.other
	}
	interval := p.Value(a.level, "overcharged_spear_base_frequency_ms") / 1000
	duration := sequenceDuration(g, p, a.level)
	if interval <= 0 || duration <= 0 {
		return
	}
	b := &f.gems.terrain
	if len(b.lances) >= q.limit {
		b.lances = b.lances[len(b.lances)-q.limit+1:]
		f.gems.add("LancesReplaced", 1)
	}
	b.lances = append(b.lances, lodgedLance{g: g, next: f.now + interval, interval: interval, end: f.now + duration, factor: factor, charged: q.spent > 0})
	f.gems.add("StormLances", 1)
}
func (f *fight) tickLances(detonate bool) {
	b := &f.gems.terrain
	active := b.lances[:0]
	for _, l := range b.lances {
		if l.next <= f.now+timeEpsilon {
			f.followupHit(l.g, l.pulseHit(), l.factor)
			f.gems.add("LancePulses", 1)
			l.next += l.interval
		}
		if !detonate && l.end > f.now+timeEpsilon {
			active = append(active, l)
		} else if l.charged || detonate {
			l.burst(f)
		}
	}
	b.lances = active
}
func (l *lodgedLance) pulseHit() *damageGroup {
	if l.charged {
		return l.g.series.follow.normal
	}
	return l.g.series.follow.charged
}

func (l *lodgedLance) burst(f *fight) {
	g := l.g
	a := g.series
	count := int(a.part.Value(a.level, "overcharged_spear_detonate_number_of_beams"))
	f.gems.add("LanceDetonations", 1)
	f.gems.add("LanceBeams", float64(count))
	for range min(a.terrain.hits, count) {
		f.followupHit(g, a.follow.burst, l.factor)
	}
	if l.charged {
		ms := g.damage.Mods.Resolve("SkillDuration", nil).Apply(a.other.Value(a.level, "base_secondary_skill_effect_duration"), modifier.Exact)
		f.gains.shocked.start(f.now, f.seconds, ms, 1)
	}
}

func (q *terrainAttack) arrow(m build.Model, a *attackSeries, r *calculation.Result) {
	q.limit = int(a.part.Value(a.level, "number_of_lightning_rods_allowed"))
	q.chains = int(min(configured(m, "rodChainContacts", 0), a.part.Value(a.level, "lightning_rod_number_of_chains_allowed")))
	q.hits = int(configured(m, "shockWaveOverlaps", 0))
	assumption(r, "attack.shockchain", "Ударная волна возникает по цели с шоком или электризацией. Число волн от соседних целей и последующих попаданий по громоотводу задаётся отдельно. Шок расходуется до проверки следующей атаки.")
}
func (f *fight) arrowChain(g *damageGroup, a *attackSeries, factor float64) {
	q := a.terrain
	shocked := f.gems.shockUntil > f.now
	active := shocked || f.hazards.electric.expires > f.now || f.gains.electrocuted
	landed := q.landed.take(g.damage.ExpectedHits()) >= 1
	if shocked && landed {
		f.scavengeShards()
		f.gems.shockUntil = 0
		f.bolts.shockUntil = 0
		f.gems.add("ArrowShocksConsumed", 1)
	}
	f.strikeOnce(g, factor)
	if !landed {
		return
	}
	if active {
		chains := int(a.part.Value(a.level, "shockchain_arrow_X_additional_chains_on_first_hitting_shocked_or_electrocuted_enemy") + g.bonus("Chains"))
		hops := min(a.nearby, max(0, chains))
		f.gems.add("ArrowShockChains", float64(hops))
		for range 1 + min(q.hits, hops) {
			f.followupHit(g, a.follow.normal, factor)
			f.gems.add("ArrowShockWaves", 1)
		}
	}
	b := &f.gems.terrain
	b.rods = slices.DeleteFunc(b.rods, func(end float64) bool { return end <= f.now })
	b.rods = append(b.rods, f.now+q.seconds)
	b.rods = b.rods[max(0, len(b.rods)-q.limit):]
	f.gems.add("ArrowRods", 1)
	for range q.chains {
		f.extraStrike(g, factor)
		f.gems.add("ArrowRodBursts", 1)
	}

}
