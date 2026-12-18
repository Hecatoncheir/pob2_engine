package engine

import "math"

// KeywordPopups, Exposure, клиент 27398086. Сначала проходит удар,
// последующие попадания проверяют окно восприимчивости.
func (f *fight) actorExposure(g *damageGroup, n float64) {
	if g.actor.fire > 0 && f.now < f.gems.orders.fireUntil {
		target := g.damage.Target
		delta := max(0, 30-target.ExposurePct)
		g.actor.extraFire += n * g.actor.fire * delta / 100
	}
	p := g.actor.skill.Stats["inflict_exposure_on_hit_%_chance"]
	if p <= 0 {
		return
	}
	f.hazards.exposures = append(f.hazards.exposures, burnWindow{f.now + 4, min(1, p/100)})
	f.gems.orders.fireUntil = f.now + 4
	f.gems.add("DjinnFireExposureHits", 1)
}

func (f *fight) fireOrder(v *minionOrder) {
	s := v.skill.Stats
	if v.skill.ID == "FireRuneFireDjinn" {
		f.gems.add("DjinnRunes", s["fire_djinn_number_of_flame_runes_placed"])
	}
	if v.skill.ID == "MassFusilladeFireDjinn" {
		f.gems.add("DjinnProjectiles", s["base_number_of_projectiles"])
	}
	if v.hits <= 0 {
		return
	}
	if f.bolts.immobilised || f.frost.until > f.now || f.gems.forge.until > f.now {
		v.hit.weight += v.hits * s["active_skill_damage_+%_final_vs_immobilised_enemies"] / 100
	}
	f.actorStrike(v.hit, v.hits)
}

func (f *fight) teleports(v *minionOrder) {
	s := v.skill.Stats
	for i := 0; i < int(v.hits); i++ {
		delay := float64(i) * v.interval
		if delay >= s["base_skill_effect_duration"]/1000 || f.now+delay > v.stop+timeEpsilon {
			break
		}
		f.orderImpact(v, f.now+delay, 1, 1+float64(i)*s["djinn_damage_+%_final_per_teleport_in_sequence"]/100)
		f.gems.add("DjinnTeleports", 1)
	}
}

func (f *fight) sandSlam(v *minionOrder) {
	s := v.skill.Stats
	extra := max(0, v.stages-1)
	bonus := extra * s["djinn_hand_slam_damage_+%_final_per_additional_stage"] / 100
	f.actorStrike(v.hit, 1)
	v.hit.weight += bonus
	area := s["djinn_hand_slam_minimum_area_of_effect_+%_final"] + extra*s["djinn_hand_slam_area_of_effect_+%_final_per_additional_stage"]
	f.gems.stats["DjinnSlamAreaPct"] = min(area, s["djinn_hand_slam_maximum_area_of_effect_+%_final"])
	f.gems.add("DjinnSlamStunBuildup", v.hit.actor.parts.Total()*(1+bonus)*(1+s["active_skill_hit_damage_stun_multiplier_+%_final"]/100))
	if f.gains.threshold > 0 {
		f.gains.stun += v.hit.actor.parts.Total() * (1 + bonus) * (1 + s["active_skill_hit_damage_stun_multiplier_+%_final"]/100)
		if f.gains.stun >= f.gains.threshold {
			f.heavyStun(v.hit)
		}
	}
	o := &f.gems.orders
	if f.now >= o.weakUntil {
		o.weakness = 0
	}
	o.weakness = math.Min(10, o.weakness+s["apply_X_stacks_of_critical_weakness_on_hit"])
	o.weakUntil = f.now + 8
	f.gems.stats["DjinnWeakness"] = o.weakness
}
