package engine

import (
	"maps"
	"math"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func shieldSkill(m build.Model, r *calculation.Result, source string, g build.Gem, choice clientmeta.Attack, main, off equipment) string {
	if off.unverified || !strings.Contains(off.definition.ID, "/Shields/") || strings.Contains(main.definition.ID, "/TwoHandWeapons/") {
		missing(r, source, "Для этого умения нужен щит во второй руке активного комплекта.")
		return ""
	}
	a := clientmeta.Actions(g.ID)[0].Root
	p := a.Parts[0]
	timing := a.Timing(g.Level)
	if timing.Base <= 0 || p.ShieldCrit(g.Level) <= 0 {
		warn(r, source, "Не найдено время удара или шанс критического удара щитом.")
		return ""
	}
	armour := off.mods.Resolve("Armour", nil).Base
	evade := off.mods.Resolve("Evasion", nil).Base
	r.Stats["ShieldArmour"], r.Stats["ShieldEvasion"] = armour, evade
	w := shieldWeapon(p, p, g.Level, armour, evade)
	w.Speed = 1 / timing.Base
	configureShield(m, r, g, a, source)
	attackHit(r, w, source, "shield."+off.definition.ID, g, choice)
	return "physical"
}

func shieldWeapon(root, p clientmeta.Part, level int, armour, evade float64) weaponStats {
	suffix := "_damage_per_15_shield_armour"
	if p.Value(level, "off_hand_maximum_added_physical"+suffix+"_and_evasion_rating") > 0 {
		suffix += "_and_evasion_rating"
		armour += evade
	}
	steps := math.Floor(armour / 15)
	roll := func(side string) float64 {
		return root.Value(level, "off_hand_weapon_"+side+"_physical_damage") + steps*p.Value(level, "off_hand_"+side+"_added_physical"+suffix)
	}
	return weaponStats{Min: roll("minimum"), Max: roll("maximum"), Crit: root.ShieldCrit(level)}
}

func configureShield(m build.Model, r *calculation.Result, g build.Gem, a clientmeta.Action, source string) {
	p, s := a.Parts[0], r.Stats
	if a.ID == "ShieldThrowPlayer" {
		configureThrow(m, s, p, g.Level)
		assumption(r, source, "Бросок вызывает у цели оцепенение. Повторное попадание на возврате задаётся отдельно. Для рывка из блока принята шкала броска щита, повторного попадания нет.")
		return
	}
	channelStats(m, r, g, a)
	s["ChannelBaseManaPerMinute"] = a.Timing(g.Level).Cost["ManaPerMinute"]
	s["ChannelHeldSeconds"] = 0
	s["RaisedShield"] = 1
	if a.ID == "ResonatingShieldPlayer" {
		assumption(r, source, "Один импульс и оплата поддержания за каждый интервал атаки. Щит поднят до конца оплаченного интервала.")
		return
	}
	s["ShieldCharge"] = 1
	if m.Config["shieldCollisionMiss"].Value != "true" {
		s["ShieldCollision"] = 1
	}
	const distanceKey = "base_additional_damage_from_distance_+%_final"
	travel := configured(m, "shieldChargeDistancePct", 0)
	s["ShieldDistanceMorePct"] = travel * (p.Value(g.Level, distanceKey) + a.QualityBonus(g.Quality, distanceKey)) / 100
	assumption(r, source, "Доля разгона задаётся отдельно. На столкнувшуюся цель приходятся контакт и конус, на соседнюю только конус. Щит поднят во время поддержания.")
}

func configureThrow(m build.Model, s map[string]float64, p clientmeta.Part, level int) {
	if m.Config["shieldDash"].Value == "true" {
		s["ShieldDash"] = 1
		return
	}
	s["DazeChance"] = p.Value(level, "base_chance_to_daze_%")
	chains := configured(m, "shieldChains", 0)
	s["ShieldFlightSeconds"] = (p.Value(level, "shield_throw_base_flight_time_ms") + chains*p.Value(level, "shield_throw_additional_flight_time_per_chain_ms")) / 1000
	if m.Config["shieldReturnHit"].Value == "true" {
		s["ShieldReturnHit"] = 1
	}
}

func (g *damageGroup) shieldCone() *damageGroup {
	a := g.series
	w := shieldWeapon(a.part, a.other, a.level, g.damage.Stats["ShieldArmour"], 0)
	cone := *g
	cone.damage.Stats = maps.Clone(g.damage.Stats)
	cone.damage.Stats["WeaponPhysicalMin"], cone.damage.Stats["WeaponPhysicalMax"] = w.Min, w.Max
	return cone.areaFollowup(a.other)
}

func (f *fight) shieldImpact(g *damageGroup, a *attackSeries, factor float64) {
	s := g.damage.Stats
	if s["ShieldCollision"] > 0 {
		f.strikeOnce(g, factor*(1+s["ShieldDistanceMorePct"]/100))
	}
	if a.follow != nil {
		f.followupHit(g, a.follow.normal, factor)
	}
}

func (f *fight) raiseChannelShield(g *damageGroup, cast float64) {
	if clientmeta.HasTag(g.id, "Channel") || g.damage.Stats["RaisedShield"] > 0 || g.bonus("ChannelThorns") > 0 {
		f.gems.guardEffects.channel = g
		f.gems.guardEffects.channelEnd = f.now + cast
	}
	if g.damage.Stats["RaisedShield"] <= 0 {
		return
	}
	if g.kinetic != nil {
		g.kinetic.rest(f.now, f.gems.stats)
		g.kinetic.begin()
		g.kinetic.end = f.now + cast
		cast = g.damage.Stats["KineticHoldSeconds"]
	}
	if g.damage.Stats["PerfectDrawSeconds"] > 0 {
		cast = g.damage.Stats["ChannelHeldSeconds"]
	}
	f.gems.shieldUntil = f.now + cast
}

func (f *fight) shieldBlock(d *sharedDefence) bool {
	if !f.gems.shieldBlockable || f.gems.shieldUntil <= 0 || f.now > f.gems.shieldUntil+timeEpsilon {
		return false
	}
	f.mountainBlock(f.gems.guardEffects.channel)
	d.stats["ChannelBlocks"]++
	if g := f.gems.guardEffects.channel; g != nil && g.damage.Stats["PerfectDrawSeconds"] > 0 {
		f.parriedChance = 1
		d.stats["Parries"]++
	}
	if g := f.gems.guardEffects.channel; g != nil && g.kinetic != nil {
		g.kinetic.blockWithBanner(f.now, d.stats, f.mounted)
		if g.kinetic.interrupted {
			f.gems.shieldUntil = 0
		}
	}
	return true
}

func (f *fight) throwShield(g *damageGroup, a *attackSeries, factor float64) {
	s := g.damage.Stats
	dazed := f.control.dazedUntil > f.now
	f.strikeOnce(g, factor)
	if s["ShieldDash"] > 0 {
		if dazed && a.sequence.landed.take(g.damage.ExpectedHits()) >= 1 {
			f.dashParry(g)
		}
		return
	}
	when := f.now + s["ShieldFlightSeconds"]
	g.ready = max(g.ready, when)
	if s["ShieldReturnHit"] > 0 && when <= f.seconds+timeEpsilon {
		f.queueAttack(scheduledAttack{hit: g, at: when, factor: factor})
	}
}

func (f *fight) dashParry(g *damageGroup) {
	if g.bonus("CannotParry") > 0 {
		return
	}
	if f.gems.guard == nil {
		f.gems.guard = &activeGuardState{disabled: true}
	}
	h := f.gems.guard
	h.expires = f.now + g.damage.Mods.Resolve("ParryDuration", nil).Apply(2, modifier.Exact)
	h.bonus = g.damage.Mods.Resolve("ParryMagnitude", nil).Apply(.5, modifier.Exact)
	f.parriedChance = 1
	f.gems.add("ShieldDashParries", 1)
}
