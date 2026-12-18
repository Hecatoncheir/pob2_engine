package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// KeywordPopups, Forged in Flame. Лимит общий для ударов персонажа.
// Заряд расходуется один раз на применение, включая все его попадания.
type forgePower struct {
	duration, until, ready, stacks float64
	marked                         bool
}
type forgingStrike struct {
	gain, interval, fire float64
	landed               remainder
}

func (f *fight) prepareForge(m build.Model, r *calculation.Result, g *damageGroup) {
	b := &f.gems.forge
	if n := configured(m, "initialForgedInFlame", 0); n > 0 {
		b.stacks = n
	}
	if g.bonus("ForgeGain") == 0 || g.minion {
		return
	}
	b.duration = configured(m, "heavyStunDuration", 0)
	if b.duration <= 0 {
		missing(r, "heavyStunDuration", "Для повторных ударов по оглушённой цели задайте длительность тяжёлого оглушения.")
	}
	u := &g.support.forge
	u.gain = g.bonus("ForgeGain")
	u.interval = g.bonus("ForgeGainCooldownMS") / 1000
	if f.gains.unique {
		u.gain = g.bonus("ForgeUnique")
	} else if m.Config["enemyRare"].Value == "true" || opponentKind(m.Config["enemyProfile"].Value) == "rare" {
		u.gain = g.bonus("ForgeRare")
	}
}

func (f *fight) forgeHit(g *damageGroup) bool {
	b := &f.gems.forge
	if !b.marked || f.now+timeEpsilon >= b.until {
		return false
	}
	u := &g.support.forge
	if u.gain > 0 && f.now+timeEpsilon >= b.ready && u.landed.take(g.damage.ExpectedHits()) > 0 {
		added := min(10-b.stacks, u.gain)
		b.ready = f.now + u.interval
		b.stacks += added
		f.gems.add("ForgedInFlameGained", added)
	}
	return true
}

func (f *fight) forgeUse(g *damageGroup) {
	g.support.forge.fire = 0
	b := &f.gems.forge
	if b.stacks < 1 || g.minion || !clientmeta.HasTag(g.id, "Slam") {
		return
	}
	b.stacks--
	g.support.forge.fire = 25
	f.gems.add("ForgedInFlameSpent", 1)
}

func (f *fight) killGlory() {
	for _, a := range f.chainState.active {
		if a.required <= 0 {
			continue
		}
		add := a.owner.killGlory()
		if add > 0 {
			a.gainGlory(add)
		}
	}
	for _, g := range f.conditional {
		g.support.combat.earn(f.now, g.killGlory())
	}
}

func (g *damageGroup) killGlory() float64 {
	n := g.bonus("SupportKillGlory")
	if n == 0 {
		return 0
	}
	return g.damage.Mods.Resolve("GloryGeneration", nil).Apply(n, modifier.Exact)
}

func needsKillEvents(groups []*damageGroup) bool {
	for _, g := range groups {
		if g.bonus("SupportKillGlory") > 0 {
			return true
		}
	}
	return false
}
