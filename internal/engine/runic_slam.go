package engine

import (
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

type runicSlam struct {
	child                *childAttack
	costPct, gain, delay float64
	boosted, placed      bool
	landed               remainder
}

func prepareRunicSlam(r *calculation.Result, g *damageGroup, source string) bool {
	if g.link != nil || g.support.slam == nil {
		warn(r, source, "Для этой последовательности ударов пока нельзя определить момент первого попадания рунического усиления.")
		return false
	}
	a := clientmeta.Actions(g.id)
	if len(a) == 0 || !a[0].Root.Has("Slam") {
		warn(r, source, "Не подтверждён тип мощного удара для рунического усиления.")
		return false
	}
	assumption(r, source+".slam", "На усиление идёт доля цены мощного удара в мане и здоровье. Без барьера проходит обычная атака. Новая руна заменяет прежнюю при пределе в одну руну. Цель остаётся в области остаточной волны.")
	return true
}

func (v *runicSlam) pay(f *fight, price float64) {
	if v == nil {
		return
	}
	amount := math.Floor(price * v.costPct / 100)
	v.placed = false
	v.boosted = amount > 0 && f.spendSequenceWard(amount)
	if v.boosted {
		f.gems.add("RunicSlamsBoosted", 1)
		f.gems.add("RunicSlamsWardSpent", amount)
	}
}

func (v *runicSlam) place(f *fight, hits float64) {
	if !v.boosted || v.placed || v.landed.take(hits) < 1 {
		return
	}
	v.placed = true
	c := v.child
	s := c.hit.damage.Stats
	c.stock.refill(f.now, s)
	if c.stock.stock <= 0 {
		return
	}
	c.stock.take(f.now, s)
	c.casts++
	before := len(f.attacks)
	f.attacks = slices.DeleteFunc(f.attacks, func(e scheduledAttack) bool { return e.hit == c.hit && e.at > f.now+timeEpsilon })
	f.gems.add("RunicSlamsReplaced", float64(before-len(f.attacks)))
	f.queueAttack(scheduledAttack{hit: c.hit, at: f.now + v.delay, factor: 1})
}

func (g *damageGroup) initRunicSlam(child *childAttack, root, part clientmeta.Part) bool {
	if root.Stats["base_number_of_runic_aftershocks_allowed"] != 1 || child.stock.stock <= 0 {
		return false
	}
	v := &runicSlam{
		child: child, costPct: root.Stats["support_slam_spend_%_supported_skill_cost_as_ward_for_runic_boost"],
		gain:  root.Stats["runic_boosted_attack_damage_%_gained_as_physical"],
		delay: g.damage.Mods.Resolve("SkillDuration", nil).Apply(part.Stats["base_skill_effect_duration"]/1000, modifier.Exact),
	}
	if v.delay <= 0 || v.gain <= 0 || v.costPct <= 0 {
		return false
	}
	g.support.slam = v
	return true
}
