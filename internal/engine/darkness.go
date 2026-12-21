package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"math"
)

const (
	grimAction    = "GrimBargainPlayer"
	cloakAction   = "CloakOfDarknessPlayer"
	eclipseAction = "EclipsePlayer"
	engulfAction  = "EngulfedInDarknessFromHitWithChaosSkillsPlayer"
)

type darknessState struct {
	infusions                                                      []darkInfusion
	illusions                                                      []float64
	nightmare                                                      *actionSeries
	pool                                                           poolBudget
	stealth, enabled                                               bool
	passiveRegen                                                   float64
	critUntil, regen, bonus, guard, duration, decayFrom, decayRate float64
	crit                                                           remainder
	eclipseWindow
	engulf engulfState
}

func darknessLimit(mods modifier.List) float64 {
	return max(0, 30+mods.Resolve("MaxDarkness", nil).Base)
}

func (v *darknessState) regenerated(from, to float64) float64 {
	return v.passiveRegen*max(0, to-from) + v.regen*max(0, min(to, v.critUntil)-from)
}

func (p *rotationPlan) prepareNight(m build.Model, r *calculation.Result) {
	f, s := p.fight, r.Stats
	v := &f.gems.night
	v.stealth = m.Config["inStealth"].Value == "true"
	v.pool.cap = darknessLimit(r.Modifiers)
	v.passiveRegen = r.Modifiers.Resolve("DarknessRegen", nil).Base
	v.pool.current = min(v.pool.cap, configured(m, "initialDarkness", configured(m, "baseDarkness", 0)))
	v.regen = s["DarknessCritRegen"]
	v.guard, v.duration = s["GuardPerDarkness"], s["DarknessGuardSeconds"]
	v.bonus = s["DarknessCountPct"] + r.Modifiers.Resolve("DarknessConsumed", nil).Increased
	v.decayFrom = 30
	v.decayRate = configured(m, "darknessDecayPerSecond", 0)
	v.engulf.prepare(m)
	if m.Config["critRecently"].Value == "true" {
		v.critUntil = 4
	}
	v.enabled = v.stealth || v.pool.current > 0 || v.regen+v.passiveRegen > 0 || v.guard > 0 || v.engulf.trigger != nil
	for _, g := range p.groups {
		v.register(m, r, g)
	}
	if !v.enabled {
		return
	}
	s["MaxDarkness"] = v.pool.cap
	s["InitialDarkness"] = v.pool.current
	if f.seconds > 30 && v.decayRate == 0 && v.passiveRegen == 0 {
		missing(r, "darknessDecayPerSecond", "После 30 секунд без получения мрака требуется его скорость потери. Укажите её для долгого боя.")
	}
	if v.pool.current > 0 && f.rage.current > 0 {
		f.displaceRage()
	}
}

func (v *darknessState) register(m build.Model, r *calculation.Result, g *damageGroup) {
	if g.rite != nil && g.rite.id == eclipseAction {
		v.source(g)
		v.enabled = true
		assumption(r, g.id, "Затмение усиливает нападения из засады за счёт текущего мрака. Во время действия учитывается постепенная потеря вместо обычного списания всего запаса. Длительность теней приостанавливается.")
	}
	v.observeShades(g.sequence)
	if g.blades != nil {
		v.shades = append(v.shades, g.blades)
	}
	if g.bonus("DarkRagePct")+g.bonus("DarkAmbushCost") > 0 {
		v.enabled = true
		if m.Config["initialDarkness"].Value == "" && m.Config["baseDarkness"].Value == "" {
			missing(r, "initialDarkness", "Укажите начальный мрак или добавьте источник его получения. Расчёт начинается с нуля.")
		}
	}
	if g.link != nil && g.link.hit.ID == "NullTrapPlayer" {
		v.enabled = true
	}
}

func (f *fight) darkAmbush(g *damageGroup) {
	v := &f.gems.night
	if !v.enabled || g.automatic || g.minion || g.link != nil || g.defensivePreparation() {
		return
	}
	if !v.breakStealth(g.id) {
		return
	}
	paid := g.bonus("DarkAmbushCost")
	if !v.stealth && !v.eclipse && (paid <= 0 || v.pool.current+timeEpsilon < paid) {
		return
	}
	v.stealth = false
	g.prepareAmbush()
	amount := math.Floor(v.pool.current + timeEpsilon)
	if paid > 0 && !v.eclipse {
		amount = min(amount, paid)
	}
	if v.eclipse {
		f.gems.add("EclipseAttacks", 1)
	} else {
		f.consumeDarkness(g, amount)
	}
	effective := amount * (1 + v.bonus/100) * (1 + g.bonus("DarkAmbushMore")/100)
	g.magic.dark = .02 * effective
	f.gems.add("AmbushingAttacks", 1)
	f.gems.stats["PeakAmbushMorePct"] = max(f.gems.stats["PeakAmbushMorePct"], 100*g.magic.dark)
}
func (f *fight) consumeDarkness(g *damageGroup, amount float64) {
	v := &f.gems.night
	if amount <= 0 {
		return
	}
	v.pool.spend(amount)
	v.infuse(f.now, amount)
	f.rage.restore(amount * g.bonus("DarkRagePct") / 100)
	if v.guard <= 0 {
		return
	}
	guard := amount * v.guard
	f.gems.add("DarknessGuardGranted", guard)
	if f.defence == nil {
		return
	}
	d := &f.defence.series
	if d.shadowEnd <= f.now {
		d.shadowGuard = 0
	}
	d.shadowGuard += guard
	d.shadowEnd = f.now + v.duration
}

func (f *fight) darkContact(g *damageGroup, hits float64) {
	v := &f.gems.night
	if !v.enabled || g.minion || hits <= 0 {
		return
	}
	if v.regen > 0 && v.crit.take(hits*g.damage.Stats["CritChance"]/100) > 0 {
		v.critUntil = f.now + 4
	}
	if v.engulf.trigger != nil && g != v.engulf.trigger.hit && clientmeta.HasTag(g.id, "Chaos") && v.engulf.landed.take(hits) > 0 {
		f.engulfTarget(nil, v.engulf.trigger.part)
	}
}

func (f *fight) darkGain(at, n float64) {
	v := &f.gems.night
	if n <= 0 {
		return
	}
	if v.eclipse {
		n *= v.gainFactor
	}
	before := v.pool.current
	v.pool.restore(n)
	gain := v.pool.current - before
	if gain <= 0 {
		return
	}
	v.decayFrom = at + 30
	f.displaceRage()
	if v.skill != nil && !v.eclipse {
		v.skill.support.combat.earn(at, gain*v.gloryRate)
	}
}

// По правилу клиента новый ресурс вытесняет прежний, если места для обоих нет.
func (f *fight) displaceRage() {
	v := &f.gems.night.pool
	loss := max(0, f.rage.current+v.current-max(v.cap, f.rage.cap))
	f.rage.current -= min(f.rage.current, loss)
	if loss > 0 {
		f.gems.add("RageLostToDarkness", loss)
	}
}
func (f *fight) darkLimit() {
	v := &f.gems.night.pool
	if v.current <= 0 {
		return
	}
	loss := max(0, f.rage.current+v.current-max(v.cap, f.rage.cap))
	v.current -= min(v.current, loss)
	if loss > 0 {
		f.gems.add("DarknessLostToRage", loss)
	}
}

func (v *darknessState) report(s map[string]float64) {
	if !v.enabled {
		return
	}
	s["DarknessRemaining"] = v.pool.current
	s["DarknessGained"] = v.pool.recovered
	s["DarknessSpent"] = v.pool.spent
	s["DarknessLost"] = v.pool.lost
}

func (g *damageGroup) prepareAmbush() {
	if b := g.blades; b != nil {
		b.fromStealth = true
		if b.ambush == nil {
			b.ambush = bladeHands(g.damage, true)
		}
		if g.series.part.Has("active_skill_skips_to_final_strike_when_ambushing") {
			b.step = b.final
		}
	}
}
