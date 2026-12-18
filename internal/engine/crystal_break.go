package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func (v *crystalPlan) breakIce(f *fight, p pulseStream) bool {
	if v.onlyOne && p.at+timeEpsilon < v.last {
		f.gems.add("ReplacedCrystals", 1)
		return false
	}
	v.explosions += float64(p.count)
	if v.shards == nil {
		return true
	}
	v.stock.refill(f.now, v.cooldown)
	n := min(v.perWall*p.count, v.stock.stock)
	for range n {
		v.stock.take(f.now, v.cooldown)
		v.shards.casts++
		if !v.miss && (v.cry || f.now+v.fragmentDelay <= f.seconds+timeEpsilon) {
			f.queueAttack(scheduledAttack{iceFragment: true, hit: v.shards.hit, at: f.now + v.fragmentDelay, factor: 1})
		}
	}
	f.gems.add("IceFragmentsCreated", float64(n))
	return true
}

func (f *fight) crystalImpale(g *damageGroup) {
	if !g.explodingIce {
		return
	}
	count := int(g.bonus("CrystalImpale") * g.support.impaleHits.take(g.damage.ExpectedHits()))
	if count <= 0 {
		return
	}
	s := g.damage.Stats
	base := s["PhysicalAverage"]
	if g.bonus("CrystalColdImpale") > 0 {
		base += s["ColdAverage"]
	}
	mult := g.damage.Mods.Resolve("ImpaleMagnitude", nil).Apply(1, modifier.Exact)
	f.hazards.impales.add(base*clientmeta.Hazards().ImpalePct/100*mult, count)
	f.darkImpales(base, count)
}
