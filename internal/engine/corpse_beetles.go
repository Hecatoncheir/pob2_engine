package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const beetleOrder = "CorpseBeetleExplode"

func (a *actionSeries) prepareBeetles(f *fight, m build.Model, r *calculation.Result) {
	c := a.creature
	rate := a.owner.damage.Mods.Resolve("CooldownRecovery", nil).Apply(1, modifier.Exact)
	a.period = a.root("base_cooldown_modifiable_repeat_interval_ms") / 1000 / max(.01, rate)
	a.next = c.last + a.period
	c.beetleLimit = a.root("maximum_corpse_beetles_allowed")
	f.gems.orders.leaveCorpses = m.Config["beetleCorpsesOnKill"].Value == "true"
	f.chainState.kills = true
	a.passiveOnly = m.Config["minionSpecial"].Value != "true"
	r.Stats["CorpseBeetlesCreated"] = 0
	assumption(r, a.owner.id, "Каждое срабатывание расходует одно доступное тело. Новые тела от убийств добавляются по условию боя. Без заданного интервала отдаётся одна команда.")
}

func (a *actionSeries) hatch(f *fight) {
	c := a.creature
	if c.count >= c.beetleLimit || f.gems.availableCorpses() < 1 {
		return
	}
	f.spendCorpses(1)
	c.count++
	f.gems.add("CorpseBeetlesCreated", 1)
}

func (a *actionSeries) explodeBeetles(f *fight, at float64) {
	c := a.creature
	f.actorAttack(c.order, at, c.count)
	f.gems.add("CorpseBeetlesExpended", c.count)
	c.count = 0
}
