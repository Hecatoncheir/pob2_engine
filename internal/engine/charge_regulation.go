package engine

import (
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func chargeRegulation(r *calculation.Result, value func(string) float64, source string) {
	s := r.Stats
	s["ChargeRegulationInterval"] = value("consume_frenzy_power_and_endurance_charge_every_x_ms") / 1000
	s["ChargeRegulationSpeedPct"] = value("charge_mastery_skill_speed_+%_with_frenzy_charges")
	s["ChargeRegulationCriticalPct"] = value("charge_mastery_crit_chance_+%_with_power_charges")
	s["ChargeRegulationDefenceMorePct"] = value("charge_mastery_armour_evasion_energy_shield_+%_final_with_endurance_charges")
	s["ChargeRegulationShieldWithEndurance"] = math.Round(s["EnergyShield"] * (1 + s["ChargeRegulationDefenceMorePct"]/100))
	assumption(r, source, "Бонус зависит от наличия хотя бы одного заряда своего типа. Увеличение ёмкости энергетического щита показано отдельно. В ротации входят скорость обычных применений, критические попадания и броня с уклонением в общей серии входящих ударов.")
}

type chargeUpkeep struct {
	interval, next, speed, critical, defence float64
	ticks, timeSaved                         float64
	spent                                    [3]float64
}

func newChargeUpkeep(s map[string]float64) chargeUpkeep {
	interval := s["ChargeRegulationInterval"]
	return chargeUpkeep{interval: interval, next: interval, speed: s["ChargeRegulationSpeedPct"],
		critical: s["ChargeRegulationCriticalPct"], defence: s["ChargeRegulationDefenceMorePct"]}
}

func (c *chargeSet) upkeepUntil(at float64) {
	u := &c.upkeep
	for u.interval > timeEpsilon && u.next <= at+timeEpsilon {
		c.advancePools(u.next)
		for i := range c.pools {
			p := &c.pools[i]
			if p.current < 1 {
				continue
			}
			p.spend(1, 0)
			p.lastSpent = u.next
			u.spent[i]++
			c.surge.gain(u.next, 1)
		}
		u.ticks++
		u.next += u.interval
	}
}

func (c *chargeSet) speedBonus(g *damageGroup) float64 {
	if g == nil || g.minion || c.pools[frenzy].current < 1 {
		return 0
	}
	return c.upkeep.speed
}

func (c *chargeSet) skillTime(g *damageGroup, normal float64) float64 {
	speed := c.speedBonus(g)
	if speed == 0 {
		return normal
	}
	increased := g.damage.Mods.Resolve("Speed", nativeScope(g)).Increased
	base := max(1, 100+increased)
	return normal * base / (base + speed)
}

func (c *chargeSet) criticalBonus(g *damageGroup) float64 {
	if g == nil || g.minion || c.pools[power].current < 1 {
		return 0
	}
	return c.upkeep.critical
}

func (c *chargeSet) criticalStats(g *damageGroup) (float64, float64) {
	mods := slices.Clone(g.damage.Mods)
	mods.Add("CritChance", modifier.Increase, c.upkeep.critical, "skill.ChargeRegulation")
	scope := nativeScope(g)
	scope["hit"] = true
	return native.CriticalStats(mods, scope)
}

func (c *chargeSet) criticalHit(g *damageGroup, d native.SkillDamage) native.SkillDamage {
	if c.criticalBonus(g) == 0 {
		return d
	}
	chance, bonus := c.criticalStats(g)
	chance = min(100, chance*(1+g.support.critMore/100))
	if chance == d.Stats["CritChance"] && bonus == d.Stats["CritBonus"] {
		return d
	}
	scaled := d.WithCritical(chance, bonus)
	g.regulationHits.AddScaled(d.DirectParts(), -1)
	g.regulationHits.AddScaled(scaled.DirectParts(), 1)
	return scaled
}

func (c *chargeSet) defenceBonus() float64 {
	if c.pools[endurance].current < 1 {
		return 0
	}
	return c.upkeep.defence
}

func (u chargeUpkeep) report(s map[string]float64) {
	if u.interval <= 0 {
		return
	}
	s["ChargeRegulationTicks"] = u.ticks
	for i, tag := range chargeNames {
		s["ChargeRegulation"+tag+"Spent"] = u.spent[i]
	}
}
