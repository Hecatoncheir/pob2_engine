package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

type engulfState struct {
	counter                *actionSeries
	trigger                *grantedClock
	trap                   *damageGroup
	linked                 clientmeta.Action
	until, delay, lifetime float64
	arrivals, impales      []float64
	extra, charges         int
	onKill, exploding      bool
	landed                 remainder
}

func (v *engulfState) prepare(m build.Model) {
	v.delay = configured(m, "darkRemnantDelay", 0)
	v.onKill = m.Config["engulfedKills"].Value == "true"
	if m.Config["enemyRare"].Value == "true" {
		v.extra = 1
	}
	if m.Config["enemyUnique"].Value == "true" {
		v.extra = 2
	}
}

func (f *fight) nullTrap(g *damageGroup, weight float64) {
	if g.link.hit.ID != "NullTrapPlayer" || weight < 1 {
		return
	}
	v := &f.gems.night.engulf
	if v.landed.take(g.damage.ExpectedHits()) < 1 {
		return
	}
	linked := clientmeta.Actions(g.id)[0].Linked
	if len(linked) < 2 || len(linked[1].Parts) == 0 {
		return
	}
	v.linked = linked[1]
	a := gemRite{id: v.linked.ID, part: v.linked.Parts[0], level: int(g.damage.Stats["LinkedLevel"])}
	f.engulfTarget(g, a)
}
func (f *fight) engulfTarget(trap *damageGroup, a gemRite) {
	v := &f.gems.night.engulf
	if v.exploding {
		return
	}
	v.counter = nil
	v.trap = trap
	v.until = f.now + a.value("base_skill_effect_duration")/1000
	v.lifetime = a.value("base_remnant_duration_ms") / 1000
	v.charges = 1 + v.extra
	f.gems.add("EngulfedApplied", 1)
}
func (f *fight) explodeDarkness(killed bool) {
	v := &f.gems.night.engulf
	if v.exploding || f.now >= v.until || killed && !v.onKill {
		return
	}
	v.exploding = true
	v.charges--
	if v.charges <= 0 || killed {
		v.until = 0
	}
	if v.counter != nil {
		v.counter.react(f, 1, f.now, 1)
	} else if v.trap != nil {
		f.strikePart(v.trap, f.hitState(v.trap), v.linked, 0, 1)
		v.trap.link.secondary++
	} else if v.trigger != nil {
		g := v.trigger.hit
		g.uses++
		f.extraStrike(g, 1)
	}
	v.exploding = false
	f.gems.add("EngulfedExplosions", 1)
	f.gems.add("DarkRemnantsCreated", 1)
	if v.delay >= v.lifetime {
		return
	}
	v.arrivals = append(v.arrivals, f.now+v.delay)
	f.collectDarkness(f.now)
}
func (f *fight) collectDarkness(at float64) {
	v := &f.gems.night.engulf
	for len(v.arrivals) > 0 && at+timeEpsilon >= v.arrivals[0] {
		f.darkGain(v.arrivals[0], 3)
		f.gems.add("DarkRemnantsCollected", 1)
		v.arrivals = v.arrivals[1:]
	}
}

func (f *fight) darkImpales(physical float64, count int) {
	v := &f.gems.night.engulf
	if physical <= 0 || f.now >= v.until {
		return
	}
	for len(v.impales) > 0 && v.impales[0] <= f.now-1+timeEpsilon {
		v.impales = v.impales[1:]
	}
	added := min(50-len(v.impales), count)
	for range added {
		v.impales = append(v.impales, f.now)
	}
	f.darkGain(f.now, float64(added))
	f.gems.add("EngulfedImpales", float64(added))
}

func grantsBlind(id string) bool {
	return id == "Metadata/Items/Gems/SkillGemSandScour" || id == "Metadata/Items/Gems/SkillGemCulturalBannerMaraketh" || id == "Metadata/Items/Gem/SkillGemBlackPowderBlitz" || id == "Metadata/Items/Gems/SkillGemDuplicity" || id == "Metadata/Items/Gems/SkillGemNullTrap" || id == "Metadata/Items/Gem/SkillGemEngulfInDarknessFromHitWithChaosSkills"
}
