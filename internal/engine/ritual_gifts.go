package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
)

const (
	selfSacrificeAction = "SelfSacrificePlayer"
	contingencyAction   = "ContingencyPlanPlayer"
)

type ritualGifts struct {
	fortress refutation
	nextAttack
	shieldEnd, shieldRate float64
	trapEnd               float64
	trapExtra, trapLimit  int
}

func (f *fight) setupGift(m build.Model, r *calculation.Result, g *damageGroup, groups []*damageGroup) {
	switch g.rite.id {
	case refutationAction:
		f.gems.gifts.fortress.setup(m, r, g)
	case mantraAction, echoAction, triskelionAction:
		f.gems.gifts.setup(m, r, g, groups)
	case contingencyAction:
		if !f.hazards.active {
			missing(r, g.id, "Для запасного плана добавьте умение, бросающее ловушки.")
		}
	case selfSacrificeAction:
		assumption(r, g.id, "Самопожертвование повторяется после окончания восстановления щита. Избыточное восстановление пропадает.")
	default:
		return
	}
	f.independent = true
}

func (f *fight) castGift(g *damageGroup) bool {
	a := g.rite
	v := &f.gems.gifts
	switch a.id {
	case eclipseAction:
		f.startEclipse(g)
	case refutationAction:
		f.raiseFortress(g)
	case mantraAction, echoAction, triskelionAction:
		f.prepareEmpower(g)
	case selfSacrificeAction:
		duration := a.value("self_sacrifice_energy_shield_recovery_duration_ms") / 1000
		cost := g.damage.Stats["LifeSacrifice"]
		pct := a.value("self_sacrifice_recover_%_of_sacrificed_life_as_energy_shield") + g.damage.Stats["SacrificeRecoveryQuality"]
		v.shieldEnd = f.now + duration
		v.shieldRate = cost * pct / 100 / max(timeEpsilon, duration)
		g.ready = max(g.ready, v.shieldEnd)
		f.gems.add("SelfSacrificedLife", cost)
	case contingencyAction:
		v.trapEnd = f.now + sequenceDuration(g, a.part, a.level)
		v.trapExtra = int(a.value("contingency_plan_additional_traps_to_attempt_to_throw"))
		v.trapLimit = int(a.value("contingency_plan_additional_max_number_of_active_traps"))
		g.ready = max(g.ready, v.trapEnd+g.damage.Stats["Cooldown"])
		f.gems.add("ContingencySeconds", min(f.seconds, v.trapEnd)-f.now)
	default:
		return false
	}
	return true
}

func (f *fight) restoreSacrifice(from, to float64) {
	v := &f.gems.gifts
	elapsed := min(to, v.shieldEnd) - from
	if elapsed <= 0 {
		return
	}
	pool := f.shieldPool()
	amount := min(max(0, f.sacrifice.max-*pool), elapsed*v.shieldRate)
	*pool += amount
	f.gems.add("SelfSacrificeShield", amount)
}
