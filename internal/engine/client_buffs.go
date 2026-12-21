package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Истечение усиления внутри паузы не должно давать восстановление за всю паузу.
func (w *procWindow) expectedSeconds(from, to float64) float64 {
	dt := 0.
	for from < to {
		chance := w.probability(from)
		if len(*w) == 0 {
			break
		}
		end := min(to, (*w)[0].end)
		dt += (end - from) * chance
		from = end
	}
	return dt
}

type combatWindows struct {
	elementUntil, ready, spent, manaThreshold, archonDuration, recovery, archonDamage float64
	ravenousStart, ravenousDuration, ravenousRate                                     float64
	sandEnd, bloodEnd, sandSpeed, bloodSpeed                                          float64
	commandChance, weakness                                                           float64
	commands                                                                          []archonProc
}

func (p *passiveFight) windows(m build.Model, mods modifier.List) {
	w := &p.effects
	has := func(k string) bool { return m.Config[k].Value == "true" }
	base := func(k string) float64 { return mods.Resolve(k, nil).Base }
	if has("markedConsumed") {
		w.weakness = min(10, base("MarkWeakness")+configured(m, "criticalWeakness", 0))
	}
	w.stanceWindows(m, mods)
	if !has("ravenous") && base("RavenousSeconds") > 0 && has("hasTotem") {
		w.ravenousRate = configured(m, "minionHitsRate", 0)
		if w.ravenousRate > 0 {
			w.ravenousStart = 1 / w.ravenousRate
			w.ravenousDuration = base("RavenousSeconds")
		}
	}
	w.commandChance = min(1, base("CommandArchonChance")/100)
	if w.commandChance == 0 && base("ManaArchon")+base("RechargeArchon") == 0 {
		return
	}
	w.enableArchon(mods, has("archon"))
	if base("ManaArchon") > 0 {
		w.manaThreshold = p.stats["Mana"]
		w.spent = min(w.manaThreshold, configured(m, "manaSpentTowardArchon", 0))
	}
	if has("shieldRechargeStarted") && base("RechargeArchon") > 0 {
		p.stats["ArchonFromRecharge"] = 0
		if p.gainArchon(0) {
			p.stats["ArchonFromRecharge"] = 1
		}
	}
}

func (w *combatWindows) enableArchon(mods modifier.List, active bool) {
	if w.archonDuration > 0 {
		return
	}
	w.archonDuration = 10
	w.recovery = 20 / max(.01, mods.Resolve("ArchonRecoveryRate", nil).Apply(1, modifier.Exact))
	w.archonDamage = mods.Resolve("ArchonEffect", nil).Apply(.25, modifier.Exact)
	if active {
		w.ready = w.archonDuration + w.recovery
	}
}

func (p *passiveFight) gainArchon(at float64) bool {
	w := &p.effects
	if at < w.ready || w.archonDuration == 0 {
		return false
	}
	w.elementUntil = at + w.archonDuration
	w.ready = w.elementUntil + w.recovery
	p.stats["ElementalArchonActivations"]++
	return true
}

func (p *passiveFight) action(g *damageGroup, at, mana float64) {
	w := &p.effects
	if w.manaThreshold > 0 && at >= w.ready {
		w.spent += mana
		if w.spent >= w.manaThreshold {
			w.spent = math.Mod(w.spent, w.manaThreshold)
			if p.gainArchon(at) {
				p.stats["ArchonFromMana"]++
			}
		}
	}
	if w.elementUntil > at && !g.automatic && clientmeta.HasTag(g.id, "Attack") {
		w.elementUntil = at
		w.ready = at + w.recovery
	}
}

func (p *passiveFight) archonHit(g *damageGroup, at, factor float64) float64 {
	w := &p.effects
	if at >= w.elementUntil || !clientmeta.IsSpell(g.id) {
		return factor
	}
	s := g.damage.Stats
	elemental := s["FireAverage"] + s["ColdAverage"] + s["LightningAverage"]
	total := elemental + s["PhysicalAverage"] + s["ChaosAverage"]
	if total <= 0 {
		return factor
	}
	p.stats["ElementalArchonHits"]++
	return factor * (1 + w.archonDamage) * elemental / total
}

func (w *combatWindows) ravenous(at float64) bool {
	if w.ravenousRate <= 0 || at < w.ravenousStart {
		return false
	}
	last := math.Floor(at*w.ravenousRate+timeEpsilon) / w.ravenousRate
	return at-last < w.ravenousDuration
}

type archonProc struct{ end, chance float64 }

func (w *combatWindows) commandSeconds(from, to float64) float64 {
	seconds := 0.
	for _, v := range w.commands {
		seconds += v.chance * max(0, min(to, v.end)-from)
	}
	return seconds
}

func (p *passiveFight) commandArchon(at float64) float64 {
	w := &p.effects
	if w.commandChance <= 0 || at < w.ready {
		return 0
	}
	// Ветви, в которых архонт уже активен или ещё восстанавливается,
	// не получают повторной попытки. Срок действующего усиления не продлевается.
	active, locked := 0., 0.
	retained := w.commands[:0]
	for _, v := range w.commands {
		if at >= v.end+w.recovery {
			continue
		}
		retained = append(retained, v)
		locked += v.chance
		if at < v.end {
			active += v.chance
		}
	}
	w.commands = retained
	chance := max(0, 1-locked) * w.commandChance
	w.commands = append(w.commands, archonProc{at + w.archonDuration, chance})
	p.stats["UndeathArchonChance"] = active + chance
	return active + chance
}

func (w *combatWindows) stanceWindows(m build.Model, mods modifier.List) {
	has := func(k string) bool { return m.Config[k].Value == "true" }
	base := func(k string) float64 { return mods.Resolve(k, nil).Base }
	age := configured(m, "baseStanceTime", 0)
	if has("onSandStance") && base("SarnSeconds") > age {
		w.sandEnd = base("SarnSeconds") - age
		w.sandSpeed = 10
	}
	if has("onBloodStance") && base("TheopolisSeconds") > age {
		w.bloodEnd = base("TheopolisSeconds") - age
		w.bloodSpeed = 10
	}
	if w.bloodEnd > 0 && w.sandEnd > 0 {
		w.sandSpeed += 5
		w.bloodSpeed += 5
	}
}
