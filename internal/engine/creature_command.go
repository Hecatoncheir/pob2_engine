package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"math"
)

func (a *actionSeries) commandReady(f *fight) float64 {
	if a.creature != nil && a.creature.beetleLimit > 0 && a.creature.count < 1 && a.next > f.now {
		return min(a.next, f.seconds)
	}
	if c := a.creature; c != nil && c.profile.Command.ID == "TangmazuMadFlightMinion" {
		return min(f.seconds, max(f.now, c.flockReady()))
	}
	if a.canCommand(f) {
		return f.now
	}
	return f.seconds
}

func (a *actionSeries) canCommand(f *fight) bool {
	c := a.creature
	if c == nil || f.now >= c.stop || c.count <= 0 {
		return false
	}
	if c.profile.Command.ID == detonateMinionAction {
		return c.targets > 0
	}
	if c.profile.Command.ID == "DeathStormSkeletonStormMageMinion" {
		return a.owner.uses == 0
	}
	return c.flock >= c.profile.Command.Stats["display_commanded_skill_ravens_expended"]
}

func (c *creature) available(m build.Model) bool {
	if c.stop <= 0 || c.count <= 0 {
		return false
	}
	switch c.profile.Command.ID {
	case detonateMinionAction:
		current := c.arsonistTargetLife(m)
		inRange := configured(m, "arsonistSearchDistance", 0) <= c.searchRadius
		return c.targets > 0 && inRange && m.Config["commandMinionAbsent"].Value != "true" && current > 0 && current <= c.detonationLimit+timeEpsilon
	case "DeathStormSkeletonStormMageMinion":
		return configured(m, "deadSkeletons", 0) >= 1
	case "TangmazuMadFlightMinion":
		return c.flockReady() <= c.stop
	}
	return true
}

func (c *creature) accumulateFlock(until float64) {
	if c.basic == nil || c.basic.actor.dot <= 0 {
		return
	}
	duration := max(0, min(c.stop, until)-c.last)
	pct := c.profile.Basic.Stats["flock_damage_over_time_+%_final_per_tangmazu_raven_in_owners_flock"]
	c.basic.weight += duration * (1 + pct*c.flock/100)
	c.last = max(c.last, until)
}

func (a *actionSeries) issueOrder(f *fight) {
	c := a.creature
	if c == nil || f.now > c.stop {
		return
	}
	skill := c.profile.Command
	at := f.now + skill.CastMS/1000
	if a.next > 0 && c.beetleLimit == 0 {
		a.next = max(a.next, at+a.period)
	}
	c.ready = max(c.ready, at)
	if c.leader != nil {
		a.planWolfAction(at)
	}
	if at > c.stop+timeEpsilon {
		return
	}
	switch skill.ID {
	case detonateMinionAction:
		c.targets--
		f.gems.add("ArsonistConsumed", 1)
		// Взрыв расходует цель и ману даже при промахе по противнику.
		if !c.explosionMiss {
			f.actorAttack(c.order, at, 1)
		}
	case "WaterBubbleWaterDjinn":
		f.placeBubble(c, at)
	case "IceArmourSkeletonMageMinion":
		f.gems.ice = c.ice
		c.ice.begin(at, f.seconds)
	case "DeathFromAboveDaemonMinion":
		c.volley(f, at)
	case "TangmazuMadFlightMinion":
		c.flight(f, at)
	case "KnifeThrowSandDjinn":
		f.actorAttack(c.order, at, min(c.overlap, skill.Stats["djinn_knife_throw_number_of_knives_created"]))
	case beetleOrder:
		a.explodeBeetles(f, at)
	case "GSPlayerHellHoundSuicideExplode":
		f.actorAttack(c.order, at, c.count)
		c.stop = at
		a.next = 0
		a.owner.ready = f.seconds
	default:
		f.actorAttack(c.order, at, 1)
	}
}

func (c *creature) volley(f *fight, at float64) {
	v := c.profile.Command.Stats
	at += v["explosion_delay_ms"] / 1000
	for i := 0; i < int(v["death_from_above_number_of_volleys"]); i++ {
		if at > c.stop+timeEpsilon {
			return
		}
		f.actorAttack(c.order, at, 1)
		at += v["death_from_above_volley_delay_ms"] / 1000
	}
}

func (c *creature) flight(f *fight, at float64) {
	v := c.profile.Command.Stats
	c.swarm(at)
	c.flock -= v["display_commanded_skill_ravens_expended"]
	tick := v["tangmazu_mad_flight_damage_tick_delay_ms"] / 1000
	end := min(c.stop, at+v["base_skill_effect_duration"]/1000)
	for t := at + tick; tick > 0 && t <= end+timeEpsilon; t += tick {
		f.actorAttack(c.order, t, 1)
	}
}

func (a *actionSeries) reportCreature(s map[string]float64, key string) {
	c := a.creature
	if c == nil {
		return
	}
	if c.ice != nil {
		c.ice.report(s, key)
	}
	c.swarm(c.stop)
	if c.profile.Command.ID == "TangmazuMadFlightMinion" {
		s[key+"RavensJoined"] = c.joined
		s[key+"RavensRemaining"] = c.flock
	}
	c.stats(s, key)
	if c.basic != nil {
		s[key+"MinionAttacks"] = c.basic.strikes
	}
	s[key+"CommandHits"] = c.order.strikes
	if a.owner.uses == 0 {
		return
	}
	v := c.profile.Command
	switch v.ID {
	case "WaterBubbleWaterDjinn":
		s[key+"BubbleLife"] = math.Floor(c.mana/100) * v.Stats["water_djinn_water_bubble_health_per_100_mana_on_target"]
		s[key+"BubbleAbsorbPct"] = v.Stats["water_djinn_water_bubble_absorb_damage_%_enemy_outside_bubble"]
		s[key+"BubbleSeconds"] = v.Stats["base_secondary_skill_effect_duration"] / 1000
	case "IceArmourSkeletonMageMinion":
		s[key+"IceArmourTakenPct"] = v.Stats["rime_damage_taken_+%_final"]
		s[key+"IceArmourSeconds"] = v.Stats["base_skill_effect_duration"] / 1000
		s[key+"IceArmourColdMin"] = v.Value(c.level, "spell_minimum_added_cold_damage")
		s[key+"IceArmourColdMax"] = v.Value(c.level, "spell_maximum_added_cold_damage")
	}
}
