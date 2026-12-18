package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
	"math"
)

func (f *fight) placeBubble(c *creature, at float64) {
	v := &minionOrder{skill: c.profile.Command, bubbleMana: c.mana}
	f.queueAttack(scheduledAttack{at: at, order: v})
}

func (f *fight) waterOrder(v *minionOrder) {
	s := f.gems.stats
	stats := v.skill.Stats
	duration := stats["base_skill_effect_duration"] / 1000
	switch v.skill.ID {
	case "WaterBubbleWaterDjinn":
		s["WaterBubbleCapacity"] = math.Floor(v.bubbleMana/100) * stats["water_djinn_water_bubble_health_per_100_mana_on_target"]
		s["WaterBubbleEnd"] = f.now + stats["base_secondary_skill_effect_duration"]/1000
		if !f.gems.orders.insideBubble {
			s["WaterBubblePct"] = stats["water_djinn_water_bubble_absorb_damage_%_enemy_outside_bubble"]
		}
	case "ESRechargeForceRestartWaterDjinn":
		if f.defence != nil {
			f.defence.series.shieldStart = f.now
		}
		s["WaterRechargeEnd"] = f.now + duration
		s["WaterRechargePct"] = stats["djinn_granted_energy_shield_recharge_rate_+%"]
	case "ChilledGroundOasisConvertWaterDjinn":
		if v.ground || f.gains.chilled.end > f.now {
			f.oasis(v, duration)
		}
	case "ChilledGroundBurstWaterDjinn":
		f.groundBurst(v)
	}
}

func (f *fight) groundBurst(v *minionOrder) {
	s, stats := f.gems.stats, v.skill.Stats
	if v.ground || f.gains.chilled.end > f.now {
		f.actorStrike(v.hit, 1)
		d := v.hit.damage
		d.Target.HitsPerUse = 1
		d.Stats = map[string]float64{"ColdAverage": v.hit.actor.average, "HitChance": 100, "FreezeMultiplier": 1 + stats["active_skill_hit_damage_freeze_multiplier_+%_final"]/100}
		if f.frost.hit(d, f.now, f.seconds) {
			f.onFreeze(d)
		}
		s["GroundBurstFreezeBuildup"] += v.hit.actor.parts.Total() * (1 + stats["active_skill_hit_damage_freeze_multiplier_+%_final"]/100)
		s["GroundBurstChillMultiplier"] = 1 + stats["active_skill_chill_as_though_damage_+%_final"]/100
	}
}

func (f *fight) oasis(v *minionOrder, duration float64) {
	s := f.gems.stats
	stats := v.skill.Stats
	s["OasisLifePct"] = stats["oasis_damage_recouped_as_life_%"]
	s["OasisManaPct"] = stats["oasis_damage_recouped_as_mana_%"]
	s["OasisFlaskRate"] = stats["oasis_x_charges_for_life_and_mana_flasks_per_minute"] / 60
	s["OasisSeconds"] += max(0, min(f.seconds, f.now+duration)-max(f.now, s["OasisEnd"]))
	s["OasisEnd"] = f.now + duration
	if s["RecoupSeconds"] <= 0 {
		s["RecoupSeconds"] = rules.Number("recoup_duration", 0)
	}
}

func (f *fight) oasisFlasks(from, to float64) {
	s := f.gems.stats
	if from >= s["OasisEnd"] {
		return
	}
	gain := f.gems.orders.flask.take(s["OasisFlaskRate"] * (min(to, s["OasisEnd"]) - from))
	if gain <= 0 {
		return
	}
	b := &f.flasks
	life := min(gain, max(0, b.lifeCap-b.life))
	mana := min(gain, max(0, b.manaCap-f.chargeFlask))
	b.life += life
	b.lifeGained += life
	f.chargeFlask += mana
	b.manaGained += mana
	s["OasisChargesPerFlask"] += gain
}

func (p *defenceSeries) oasisRecovery(s map[string]float64, hit float64) {
	if p.at >= s["OasisEnd"] || s["RecoupSeconds"] <= 0 {
		return
	}
	for _, pool := range []string{"Life", "Mana"} {
		amount := hit * s["Oasis"+pool+"Pct"] / 100
		d := s["RecoupSeconds"]
		p.recoup = append(p.recoup, recoupWindow{p.at + d, amount / d, pool})
		s["Oasis"+pool+"Scheduled"] += amount
	}
}

func (p *defenceSeries) waterBubble(hit float64, s map[string]float64) float64 {
	if hit <= 0 || p.at >= s["WaterBubbleEnd"] {
		return hit
	}
	amount := min(s["WaterBubbleCapacity"], hit*s["WaterBubblePct"]/100)
	s["WaterBubbleAbsorbed"] += amount
	s["WaterBubbleCapacity"] -= amount
	return hit - amount
}

func (p *defenceSeries) waterRecharge(s map[string]float64, at, elapsed float64) float64 {
	seconds := max(0, min(at, s["WaterRechargeEnd"])-max(p.at, p.shieldStart))
	amount := s["EnergyShieldRechargePerSecond"] * (elapsed + seconds*s["WaterRechargePct"]/100)
	if seconds > 0 {
		s["WaterShieldRecovered"] += min(amount, max(0, s["EnergyShield"]-p.shield))
	}
	return amount
}
