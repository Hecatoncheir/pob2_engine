package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"math"
)

func (v *minionOrder) setupSquire(m build.Model, r *calculation.Result) {
	// Длительность действия оруженосца уже включена в отдачу этих команд.
	v.delay = 0
	v.dual = m.Config["squireDualWield"].Value == "true"
	s := v.skill.Stats
	switch v.skill.ID {
	case "LeapSlamSquire":
		if configured(m, "squireLeapDistance", 0)*10 >= s["leap_slam_animation_distance_threshold"] {
			v.delay = s["skill_added_attack_time_by_distance_ms"] / 1000
		}
	case "ShieldWallSquire":
		v.interval = configured(m, "wallBreakDelay", s["base_skill_effect_duration"]/1000)
		v.slam = m.Config["wallSlam"].Value == "true"
		v.hits = configured(m, "wallSegments", 1)
	}
	assumption(r, v.key, "Урон оруженосца берётся по уровню существа или заданному базовому попаданию. Для стены учитываются время разрушения и число попавших участков.")
}

func (f *fight) squireOrder(v *minionOrder) {
	s := v.skill.Stats
	switch v.skill.ID {
	case "WarcrySquire":
		step := s["warcry_empowers_per_X_monster_power"]
		power := min(f.cry.power, s["warcry_empowers_per_X_monster_power_mp_cap"])
		if power > 0 && step > 0 {
			f.gems.orders.exertions = max(1, math.Floor(power/step))
			f.gems.orders.extraFire = s["infernal_cry_exerted_attack_all_damage_%_to_gain_as_fire_%"]
			f.gems.add("SquireExertions", f.gems.orders.exertions)
		}
	case "LeapSlamSquire":
		f.actorStrike(v.hit, 1)
		if v.dual {
			v.hit.weight += 2*(1+s["active_skill_damage_+%_final_while_dual_wielding"]/100) - 1
		}
	case "ShieldWallSquire":
		f.squireWall(v)
	}
}
func (f *fight) squireWall(v *minionOrder) {
	s := v.skill.Stats
	v.owner.ready = max(v.owner.ready, f.now+v.interval)
	if v.interval > s["base_skill_effect_duration"]/1000 {
		return
	}
	multiplier := 1.
	if v.slam {
		multiplier += s["shield_wall_damage_+%_final_when_slammed"] / 100
	} else if v.interval < .5 {
		multiplier += s["shield_wall_damage_+%_final_for_first_500_ms_when_not_killed_by_self"] / 100
	}
	f.orderImpact(v, f.now+v.interval, v.hits, multiplier)
}

func (f *fight) exertSquire(g *damageGroup) {
	g.squireFire = 0
	v := &f.gems.orders
	if v.exertions <= 0 || g.minion || g.automatic || !clientmeta.HasTag(g.id, "Attack") {
		return
	}
	v.exertions--
	g.squireFire = v.extraFire
	f.gems.add("SquireEmpoweredUses", 1)
}

func (g *damageGroup) squireBonus() {
	if g.squireFire > 0 {
		var gain [5]float64
		gain[2] = g.squireFire
		g.damage = g.addTimedDamage(g.damage, gain, 0)
	}
}
