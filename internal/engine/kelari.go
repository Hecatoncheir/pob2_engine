package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

const beetleSwarmAction = "BeetleSwarmPlayer"

type beetleSwarm struct {
	group                                        *damageGroup
	next, corpse, period, consume, travel, limit float64
	arrivals                                     []float64
	physical                                     float64
}

func describeSwarm(r *calculation.Result, g build.Gem, a clientmeta.Action, source string) {
	s := r.Stats
	rate := max(.01, r.Modifiers.Resolve("CooldownRecovery", nil).Apply(1, modifier.Exact))
	p := a.Parts[0]
	key := "maximum_beetle_swarm_beetles_allowed"
	s["BeetleLimit"] = math.Floor(p.Value(g.Level, key) + a.QualityBonus(g.Quality, key))
	s["BeetlePeriod"] = p.Value(g.Level, "base_cooldown_modifiable_repeat_interval_ms") / 1000 / rate
	s["BeetleCorpsePeriod"] = p.Value(g.Level, "base_secondary_cooldown_modifiable_repeat_interval_ms") / 1000 / rate
	s["MinionGemLevel"] = float64(g.Level)
	assumption(r, source, "Рой Келари. За один доступный труп принимается один дополнительный жук. Подход к цели задаётся в условиях, после подхода отсчитывается время взрыва.")
}

func (f *fight) setupSwarms(m build.Model, groups []*damageGroup) {
	for _, g := range groups {
		s := g.damage.Stats
		if s["BeetleLimit"] <= 0 || g.rate <= 0 || s["BeetlePeriod"] <= 0 || s["BeetleCorpsePeriod"] <= 0 {
			continue
		}
		g.blast = minionBlast(m, g, clientmeta.BeetleBlast(), int(s["MinionGemLevel"]))
		period, consume := s["BeetlePeriod"], s["BeetleCorpsePeriod"]
		travel := configured(m, "minionTravelSeconds", 0) + g.blast.skill.CastMS/1000
		b := &beetleSwarm{group: g, next: period, corpse: consume, period: period, consume: consume, limit: s["BeetleLimit"], travel: travel}
		g.swarm = b
		f.swarms = append(f.swarms, b)
	}
}

func (f *fight) swarmBoundary(end float64) float64 {
	for _, b := range f.swarms {
		end = min(end, b.next, b.corpse)
		if len(b.arrivals) > 0 {
			end = min(end, b.arrivals[0])
		}
	}
	return end
}

func (f *fight) advanceSwarms() {
	for _, b := range f.swarms {
		for len(b.arrivals) > 0 && b.arrivals[0] <= f.now+timeEpsilon {
			b.explode(f)
			b.arrivals = b.arrivals[1:]
		}
		if b.next <= f.now+timeEpsilon {
			b.spawn(f)
			b.next += b.period
		}
		if b.corpse <= f.now+timeEpsilon {
			if f.gems.corpses > 0 && b.spawn(f) {
				f.gems.corpses--
				f.gems.add("BeetleCorpses", 1)
			}
			b.corpse += b.consume
		}
	}
}

func (b *beetleSwarm) spawn(f *fight) bool {
	if float64(len(b.arrivals)) >= b.limit {
		return false
	}
	b.arrivals = append(b.arrivals, f.now+b.travel)
	f.gems.add("BeetlesSummoned", 1)
	return true
}

func (b *beetleSwarm) explode(f *fight) {
	h := b.group.blast
	t := b.group.damage.Target
	if f.armour != nil {
		t.Armour, t.BrokenArmour = f.armour.left, f.armour.broken
		amount := h.skill.Stats["apply_X_armour_break_on_hit"]
		f.armour.apply(f.now, amount, clientmeta.Hazards().ArmourBreakSeconds)
		f.armour.record(f.now)
		f.gems.add("BeetleArmourBreak", amount)
	}
	b.physical += t.PhysicalHit(h.average, h.chance, h.bonus)
	f.gems.add("BeetleExplosions", 1)
}

func (b *beetleSwarm) contribution(seconds float64) native.Contribution {
	p := native.Contribution{Hits: b.physical / seconds}
	p.Parts.Add("Physical", p.Hits)
	return p
}
