package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
)

const agonyAction = "InevitableAgonyPlayer"
const agonyFraction = "curse_pain_synchronisation_base_recorded_damage_%_to_apply"

// Потеря здоровья при разрядке не является попаданием и не создаёт новый запас.
type agonyState struct {
	hp, shield, until, fraction                         float64
	duration, pending, lost, last, lethal, applications float64
}

func (f *fight) prepareAgony(m build.Model, r *calculation.Result) {
	if f.agony != nil {
		warn(r, "rotation.agony", "Повторное наложение «Неизбежной агонии» до окончания эффекта не рассчитано. Сохраняется действующий эффект.")
		return
	}
	hp := r.Stats["EnemyLife"]
	if hp > 0 {
		hp *= configured(m, "enemyLifePct", 100) / 100
	} else {
		hp = math.Inf(1)
	}
	f.agony = &agonyState{hp: hp, shield: r.Stats["EnemyEnergyShield"]}
}

func (f *fight) castAgony(g *damageGroup) {
	a := f.agony
	if a == nil || a.hp <= 0 {
		g.ready = math.Inf(1)
		return
	}
	if a.until == 0 {
		a.duration = g.damage.Stats["SkillEffectSeconds"]
		a.fraction = g.damage.Stats["AgonyFractionPct"] / 100
		a.until = f.now + a.duration
		a.applications++
	}
	g.ready = max(g.ready, a.until)
}

func (a *agonyState) advance(now float64) {
	if a != nil && a.until > 0 && now+timeEpsilon >= a.until {
		a.release(a.until)
	}
}

func (a *agonyState) hit(now, damage float64) {
	if a == nil || damage <= 0 || a.hp <= 0 {
		return
	}
	a.advance(now)
	absorbed := min(damage, a.shield)
	a.shield -= absorbed
	a.hp = max(0, a.hp-(damage-absorbed))
	if a.hp == 0 {
		a.until, a.pending = 0, 0
		return
	}
	if a.until == 0 {
		return
	}
	a.pending += damage * a.fraction
	if a.pending >= a.hp {
		a.release(now)
	}
}

func (a *agonyState) release(at float64) {
	loss := min(a.pending, a.hp)
	a.hp -= loss
	a.lost += loss
	a.last = at
	if a.hp == 0 && loss > 0 {
		a.lethal = at
	}
	a.pending, a.until = 0, 0
}

func (a *agonyState) report(s map[string]float64, seconds float64) {
	if a == nil || seconds <= 0 {
		return
	}
	s["AgonyApplications"] = a.applications
	s["AgonyDuration"] = a.duration
	s["AgonyPending"] = a.pending
	s["AgonyLifeLoss"] = a.lost
	s["AgonyLifeLossPerSecond"] = a.lost / seconds
	s["AgonyLastRelease"] = a.last
	s["AgonyLethalAt"] = a.lethal
}
