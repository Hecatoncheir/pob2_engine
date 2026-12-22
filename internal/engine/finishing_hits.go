package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type finishingState struct {
	tear, bleeding, aligned, primed bool
	forcedBurn                      bool
	strike                          *damageGroup
	threshold                       float64
	credit, alignment               remainder
	blood                           native.BleedSeries
	intimidated                     buffWindow
	late                            []float64
}

func (f *fight) setupFinishing(m build.Model, r *calculation.Result, groups []*damageGroup) {
	v := &f.gems.finishing
	for _, g := range groups {
		if g.bonus("AlignedCrush") > 0 {
			v.aligned = true
			v.primed = f.charges.primed
			v.threshold = overloadThresholds[enemyRank(m)] / 100
			v.forcedBurn = m.Config["enemyIgnited"].Value == "true"
			f.hazards.trackIgnition = true
			assumption(r, g.id, "Сизигия проверяет поджог и разрушение брони до попадания. Начальная готовность к оглушению расходуется первым тяжёлым оглушением.")
		}
		if g.bonus("BleedingKillRepeat") > 0 {
			v.tear = true
			if configured(m, "baseKills", 0) <= 0 {
				missing(r, "baseKills", "Для повторных эффектов Разрыва укажите число добитых персонажем противников.")
			}
			v.bleeding = m.Config["enemyBleeding"].Value == "true"
			assumption(r, g.id, "Убийства персонажа приписываются последнему попавшему умению. Повторы эффектов на истекающей кровью цели учитываются по мере накопления шанса.")
		}
	}
}

func (f *fight) trackFinishing(g *damageGroup, chance, more float64) {
	v := &f.gems.finishing
	if g.minion || g.automatic {
		return
	}
	if v.tear {
		if g.damage.ExpectedHits() > 0 {
			v.strike = g
		}
		v.blood.Add(g.damage, f.now, chance, more)
	}
	if !v.aligned || g.bonus("AlignedCrush") == 0 {
		return
	}
	g.support.procs.aligned = false
	if !g.damage.Target.BrokenArmour {
		return
	}
	p := 1.
	if !v.forcedBurn {
		p = f.hazards.ignition(f.now)
	}
	g.support.procs.aligned = v.alignment.take(p*min(1, g.damage.ExpectedHits())) > 0
}
func (f *fight) crushAligned(g *damageGroup) bool {
	v := &f.gems.finishing
	if !g.support.procs.aligned || (!v.primed && f.gains.stun < v.threshold*f.gains.threshold) {
		return false
	}
	f.gems.add("AlignedCrushingBlows", 1)
	return true
}
func (f *fight) intimidateAligned(g *damageGroup) {
	v := &f.gems.finishing
	v.primed = false
	if !g.support.procs.aligned || g.bonus("AlignedIntimidate") == 0 {
		return
	}
	v.intimidated.start(f.now, f.seconds, 4000, f.passive.intimidatePct)
	s := f.gems.stats
	s["AlignedIntimidateEnd"] = v.intimidated.end
	s["AlignedIntimidatePct"] = v.intimidated.value
	s["AlignedIntimidateSeconds"] = v.intimidated.uptime
}

func (v *finishingState) repeatKill(now float64) bool {
	if !v.tear || v.strike == nil {
		return false
	}
	if !v.bleeding {
		if loss, _ := v.blood.Window(now, now); loss <= 0 {
			return false
		}
	}
	return v.credit.take(v.strike.bonus("BleedingKillRepeat")/100) > 0
}
func (f *fight) playerKill(to float64) {
	p, v := &f.passive, &f.gems.finishing
	if f.gems.stats["QueenHeraldLeavesCorpse"] > 0 {
		f.gems.corpses++
		f.gems.add("QueenHeraldCorpsesCreated", 1)
	}
	f.awardKill(p.bounty, true)
	f.rage.restore(p.killRage)
	f.life.restore(p.perKill)
	if !v.repeatKill(to) {
		return
	}
	f.gems.add("RepeatedKillEffects", 1)
	f.awardKill(p.bounty, true)
	f.rage.restore(p.killRage)
	f.life.restore(p.perKill)
	if p.bountyLate > 0 {
		v.late = append(v.late, to+4)
	}
	f.hazards.kills.reward(f)
}
func (f *fight) delayedRepeat(to float64) {
	v := &f.gems.finishing
	for len(v.late) > 0 && v.late[0] <= to+timeEpsilon {
		f.awardKill(f.passive.bountyLate, false)
		v.late = v.late[1:]
	}
}
