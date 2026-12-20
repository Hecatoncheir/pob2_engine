package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func (v *childAttack) prepareRune(a clientmeta.Action, level int) bool {
	if v.event != onRunicStun && v.event != onRunicBreak {
		return true
	}
	v.ward = a.Timing(level).Cost["Ward"]
	part := a.Parts[0]
	if v.event == onRunicStun {
		v.hit.damage.Stats["CannotStun"] = 1
		return v.ward > 0 && part.Value(level, "active_skill_hit_damage_stun_multiplier_+%_final") == -100
	}
	v.projectiles = part.Value(level, "base_number_of_projectiles")
	return v.ward > 0 && v.projectiles > 0 && part.Value(level, "triggered_by_support_rune_forged_blades_%") == 100
}

func (p *rotationPlan) describeRune(v *childAttack, r *calculation.Result, source string) {
	if r.Stats["MaxRunicWard"] < v.ward {
		assumption(r, source+".ward", "Начального запаса рунической защиты недостаточно. Перед каждым срабатыванием проверяется текущий запас.")
	}
	if v.event == onRunicBreak {
		assumption(r, source+".nova", "При нехватке рунической защиты разрушение брони сохраняется. Клинки не попадают в исходного противника. Показан урон одного снаряда по другой цели с исходной бронёй до её разрушения.")
		return
	}
	if p.fight.gains.threshold <= 0 && r.Stats["MaxRunicWard"] >= v.ward {
		missing(r, "enemyHeavyStunThreshold", "Укажите порог тяжёлого оглушения для срабатывания сотрясающих рун.")
	}
	assumption(r, source+".wave", "Ударная волна расходует руническую защиту при тяжёлом оглушении усиленной атакой. Волна сама не оглушает.")
}

func (f *fight) runicStun(g *damageGroup) {
	for _, v := range g.children {
		if v.event == onRunicStun && f.spendSequenceWard(v.ward) {
			v.cast(f)
		}
	}
}

// Стоимость проверяется до снятия разрушения брони. Снаряды разлетаются
// от исходной цели и не добавляют попаданий по ней в общую ротацию.
func (f *fight) runicBreak(g *damageGroup) bool {
	for _, v := range g.children {
		if v.event != onRunicBreak {
			continue
		}
		if !f.spendSequenceWard(v.ward) {
			return false
		}
		v.casts++
		f.gems.add("RuneforgedProjectiles", v.projectiles)
		f.gems.stats["RuneforgedOtherTargetHit"] = v.otherTargetHit(f.armour.base)
	}
	return true
}

func (v *childAttack) otherTargetHit(armour float64) float64 {
	d := v.hit.damage
	if d.Target.BrokenArmour && v.hit.armour.alternate.Stats != nil {
		d = v.hit.armour.alternate
	}
	d.Target.Armour = armour
	d.Target.BrokenArmour, d.Target.SunderedArmour = false, false
	d.Target.BreakEffects = native.ArmourEffects{}
	return d.DamageOnHit()
}
