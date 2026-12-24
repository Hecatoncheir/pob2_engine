package engine

import "math"

// Условные события, для которых не существует постоянной прибавки к DPS.
// Отсутствие наблюдений не приравнивается к срабатыванию каждого эффекта.
func (c clientScenario) affinityEvents() {
	if c.s["AffinitySteps"] == 0 {
		return
	}
	c.affinityTriggers()
	c.affinityHits()
	c.affinityMovement()
	c.affinityAllies()
	c.affinityDurations()
}

func (c clientScenario) affinityTriggers() {
	s := c.s
	if c.has("OvergrowChance") {
		s["OvergrownPlants"] = max(s["OvergrownPlants"], c.input("plantsNearby")*c.chance("OvergrowChance"))
	}
	if c.has("BreakOnHeavyStun") && c.flags["enemyHeavyStunned"] {
		s["ArmourBrokenOnHeavyStun"] = c.apply("ArmourBreak", c.input("enemyArmour")*c.chance("BreakOnHeavyStun"))
	}
	if c.has("IncomingWither") {
		s["IncomingWitherFactor"] = c.apply("IncomingWither", 1)
	}
	if c.has("CurseResistImmune") {
		s["ElementalResistanceLossFromCurses"] = 0
	}
}

func (c clientScenario) affinityHits() {
	s := c.s
	hits := c.input("baseHits")
	if c.has("BlindOnShock") && c.flags["enemyShocked"] {
		s["ShockBlindSeconds"] = 4
	}
	if c.has("PlantPin") {
		s["PinSourceDamage"] = max(s["PinSourceDamage"], s["PhysicalAverage"])
	}
	if c.has("MaimBleeding") && c.flags["enemyBleeding"] && c.flags["attackSkill"] {
		s["MaimProbability"] = 1 - math.Pow(1-c.chance("MaimBleeding"), hits)
	}
	if c.has("BoneGainChance") && c.flags["rareOrUnique"] {
		s["ExpectedDefilerGains"] = hits * c.chance("BoneGainChance")
	}
	if c.has("SpellExtraProjectilesChance") && c.flags["spellSkill"] && c.flags["projectileSkill"] {
		s["MeanExtraSpellProjectiles"] = 2 * c.chance("SpellExtraProjectilesChance")
	}
	if c.has("ComboLifeRecovery") {
		s["LifePerSecondFromCombo"] = s["Life"] * c.input("spentCombo") * c.chance("ComboLifeRecovery") / 4
	}
	if c.has("CursedCorpseDestroy") && c.flags["enemyCursedByYou"] {
		s["CursedCorpsesDestroyed"] = c.input("recentKills")
	}
}

func (c clientScenario) affinityMovement() {
	s := c.s
	if c.flags["sprinting"] {
		s["SprintSpeedBonus"] += s["AffinityBonus.SprintSpeed"]
		if c.has("SprintStunImmune") && c.flags["hitRecently"] {
			s["SprintHeavyStun"] = 0
		}
		if c.has("CleanseOnSprint") {
			s["AilmentsRemovedOnSprint"] = 1
		}
	}
	if c.has("CleanseOnDodge") {
		s["AilmentsRemovedOnNextDodge"] = 1
	}
	if c.has("DodgeSpeed") {
		s["DodgeTimeFactor"] = 1 / c.apply("DodgeSpeed", 1)
	}
	if c.has("DodgeSlowImmune") {
		s["SlowDuringDodgePct"] = 0
	}
	if c.has("AttackLightStunImmune") && c.flags["attackSkill"] {
		s["ExpectedLightStuns"] = 0
	}
	if c.has("MeleeRange") && c.flags["meleeSkill"] {
		s["StrikeRangeMetres"] = max(s["StrikeRangeMetres"], c.input("baseMeleeRange")) + c.base("MeleeRange")
	}
}

func (c clientScenario) affinityAllies() {
	if !c.flags["allyNearby"] {
		return
	}
	for _, k := range []string{"AllyElementalResist", "AllyChaosResist", "AllyResistMax", "AllyRegenPct", "AllyManaRegen", "AllyThreshold", "AllyAilmentDuration"} {
		if v := c.s["AffinityBonus."+k]; v != 0 {
			c.s[k+"InPresence"] = v
		}
	}
}

func (c clientScenario) affinityDurations() {
	s := c.s
	if c.has("BuffExpiry") {
		s["BuffTimeFactor"] = 1 / max(.01, c.apply("BuffExpiry", 1))
	}
	if c.has("DebuffExpiry") {
		s["DebuffTimeFactor"] = 1 / max(.01, c.apply("DebuffExpiry", 1))
	}
	if c.has("PermanentWither") {
		s["WitherExpires"] = 0
	}
	if c.has("CoverInAshSeconds") && c.input("baseHits") > 0 {
		s["AshSecondsPerHit"] = c.base("CoverInAshSeconds")
	}
	if c.has("ImpaleMaimSeconds") {
		s["MaimOnExtractionSeconds"] = c.base("ImpaleMaimSeconds")
	}
	if c.has("ComboFalloff") {
		s["ComboDurationFactor"] = 1 / max(.01, c.apply("ComboFalloff", 1))
	}
}

// Срабатывание требует перехода через порог. Пока жизнь остаётся низкой,
// повторного восстановления нет даже после истечения перезарядки.
func (p *defenceSeries) affinityLowLife(before float64, s map[string]float64) {
	limit := s["Life"] * .35
	if p.life <= 0 || p.life > limit || before <= limit {
		return
	}
	if s["AffinityBonus.CleanseLowLife"] > 0 {
		s["DamagingAilmentCleanses"]++
	}
	if pct := s["AffinityBonus.LifeOnLowLife"]; pct > 0 && p.at >= p.nextLowRecovery {
		p.nextLowRecovery = p.at + 30
		p.recoup = append(p.recoup, recoupWindow{p.at + 10, s["Life"] * pct / 1000, "Life"})
		s["LowLifeRecoveries"]++
	}
}
