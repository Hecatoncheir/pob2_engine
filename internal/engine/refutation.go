package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"math"
)

const refutationAction = "RefutationPlayer"

type refutation struct {
	skill *damageGroup
	stun  activeGuardState
	end   float64
}

func (v *refutation) setup(m build.Model, r *calculation.Result, g *damageGroup) {
	v.stun.projectile = m.Config["guardProjectile"].Value == "true"
	if r.Stats["MaxRunicWard"] < g.damage.Stats["RefutationMinimum"] {
		missing(r, g.id, "Отвержение требует рунической защиты. Нужен её доступный запас на момент применения.")
	}
	if configured(m, "incomingInterval", 0) <= 0 {
		diagnostic(r, "info", g.id, "Для оценки блока и парирования задайте урон и интервал ударов противника.")
	}
	assumption(r, g.id, "Отвержение расходует запас перед началом эффекта. Накопление тяжёлого оглушения от блоков оценивается по урону после защиты.")
}
func (f *fight) raiseFortress(g *damageGroup) {
	a := g.rite
	v := &f.gems.gifts.fortress
	cost := *f.chainState.pool(f)
	if cost < g.damage.Stats["RefutationMinimum"] || !f.spendSequenceWard(cost) {
		return
	}
	v.skill = g
	v.end = f.now + sequenceDuration(g, a.part, a.level)
	g.ready = v.end + g.damage.Stats["Cooldown"]
	pct := a.value("runic_fortress_stun_threshold_+%_final") + g.damage.Stats["RefutationQuality"] + math.Floor(cost/10)*a.value("runic_fortress_stun_threshold_+%_final_per_10_ward_spent")
	v.stun.threshold = f.gems.stats["StunThreshold"] * max(0, 1+pct/100)
	f.gems.stats["RefutationThreshold"] = v.stun.threshold
	f.gems.add("RefutationWard", cost)
}
func (f *fight) fortressBlock(d *sharedDefence) bool {
	v := &f.gems.gifts.fortress
	if f.now >= v.end || !f.gems.shieldBlockable {
		return false
	}
	g, s := v.skill, d.stats
	s["RefutationBlocks"]++
	s["ActiveBlocks"]++
	f.mountainBlock(g)
	if v.stun.heavyStun(s, f.now) {
		v.end = f.now
		g.ready = f.now + g.damage.Stats["Cooldown"]
	}
	if g.bonus("CannotParry") > 0 {
		return true
	}
	if f.gems.guard == nil {
		f.gems.guard = &activeGuardState{disabled: true}
	}
	h := f.gems.guard
	base := 2 + g.rite.value("parry_duration_ms_+")/1000
	s["ParriedDuration"] = g.damage.Mods.Resolve("ParryDuration", nil).Apply(base, modifier.Exact)
	h.expires = f.now + s["ParriedDuration"]
	h.bonus = g.damage.Mods.Resolve("ParryMagnitude", nil).Apply(.5, modifier.Exact)
	f.parry.melee, f.parry.projectile = !v.stun.projectile, v.stun.projectile
	f.parriedChance = 1
	s["Parries"]++
	return true
}
