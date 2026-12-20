package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const breachSupport = "Metadata/Items/Gem/SupportGemBreachlordsAmalgam"

func (a supportAction) breachReturn(g build.Gem) bool {
	if g.ID != breachSupport {
		return false
	}
	chains := clientmeta.Actions(g.ID)
	if len(chains) != 1 || len(chains[0].Root.Parts) != 1 {
		return false
	}
	root := chains[0].Root
	p := root.Parts[0]
	cd := root.Cooldown[g.Level]
	if cd[0] <= 0 || cd[1] <= 0 || !p.Has("projectiles_return") || !p.Has("returning_projectiles_always_pierce") {
		return false
	}
	s := a.r.Stats
	if s["BaseCooldown"] > 0 {
		warn(a.r, a.source, "Слияние Повелителя Разлома неприменимо к умению с собственной перезарядкой.")
		return true
	}
	s["BaseCooldown"] = float64(cd[1]) / 1000
	s["StoredUses"] = float64(cd[0])
	a.r.Modifiers.Add("BaseCooldown", modifier.Base, s["BaseCooldown"], a.source)
	s["BreachReturn"] = 1
	s["BreachReturnSeconds"] = a.input("breachReturnSeconds")
	if a.m.Config["breachReturnMiss"].Value == "true" {
		s["BreachReturnMiss"] = 1
	}
	assumption(a.r, a.source, "За применение учитывается один обратный проход сквозь цель. Задержку и выход цели с обратного пути можно указать в условиях. Цепь и взрывы на обратном пути не повторяются.")
	return true
}

// На обратном пути снаряд всегда пронзает цели. Это попадание, а не
// новое применение. Оно не расходует ману, запас применений и заряды.
func (f *fight) scheduleReturn(g *damageGroup, factor float64) {
	if g.automatic || g.damage.Stats["BreachReturnMiss"] > 0 {
		return
	}
	at := f.now + g.damage.Stats["BreachReturnSeconds"]
	if at > f.seconds+timeEpsilon {
		return
	}
	f.queueAttack(scheduledAttack{at: at, hit: g, factor: factor, returning: true})
}

func (f *fight) returnHit(e scheduledAttack) {
	g := e.hit
	original := g.damage.Target.HitsPerUse
	g.damage.Target.HitsPerUse = 1
	f.extraStrike(g, e.factor)
	g.damage.Target.HitsPerUse = original
	f.gems.add("BreachReturnHits", g.damage.ExpectedHits()/max(1, original))
}
