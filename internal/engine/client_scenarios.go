package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// Сценарий вычисляет последствия одного указанного события или серии
// с заданным числом событий. Урон по соседям не входит в DPS основной цели.
type clientScenario struct {
	m        build.Model
	s        map[string]float64
	mods     modifier.List
	flags    native.Conditions
	seconds  float64
	observed map[string]float64
}

func clientScenarios(m build.Model, r *calculation.Result, flags native.Conditions, groups []*damageGroup) {
	c := clientScenario{m: m, s: r.Stats, mods: r.Modifiers, flags: flags, seconds: max(1, configured(m, "rotationSeconds", 10))}
	if v := c.s["RotationSeconds"]; v > 0 {
		c.seconds = v
	}
	plagueDamage(m, r, groups)
	if flags == nil {
		if c.s["ChayulaExplosions"] > 0 {
			c.nearbyExplosions(c.input("nearbyEnemies"))
		}
		if c.s["MaliceApplications"] > 0 {
			c.targetHealth()
		}
		return
	}
	c.observe(groups)
	c.hiddenPassives()
	c.defence()
	c.ailments()
	c.timeOfNeed()
	c.attack()
	c.projectiles()
	c.terrainChains()
	c.objects()
	c.summons()
	c.buffs()
	c.sustain()
	c.kills()
	c.charges()
	c.consequences()
	c.affinityEvents()
}

func (c clientScenario) base(key string) float64 { return c.mods.Resolve(key, nil).Base }
func (c clientScenario) has(key string) bool     { return c.mods.Resolve(key, nil).Known }
func (c clientScenario) input(key string) float64 {
	return max(0, configured(c.m, key, c.observed[key]))
}
func (c clientScenario) chance(key string) float64 { return min(1, max(0, c.base(key)/100)) }
func (c clientScenario) apply(key string, v float64) float64 {
	return max(0, c.mods.Resolve(key, nil).Apply(v, modifier.Exact))
}
func (c clientScenario) scale(key, input, output string) {
	if c.m.Config[input].Value != "" {
		c.s[output] = c.apply(key, c.input(input))
	}
}
func (c clientScenario) rate(key, input, output string) {
	if c.m.Config[input].Value != "" {
		c.s[output] = c.input(input) / max(.01, c.apply(key, 1))
	}
}
func (c clientScenario) events(key, input, output string) {
	if _, ok := c.observed[input]; c.has(key) && (ok || c.m.Config[input].Value != "") {
		c.s[output] = c.input(input) * c.chance(key)
	}
}

func (c clientScenario) defence() {
	s := c.s
	c.rate("BlockRecovery", "blockStun", "BlockRecoverySeconds")
	c.scale("ArmourBreakTaken", "incomingBreak", "IncomingArmourLost")
	c.scale("BlockingMovePenalty", "blockPenalty", "BlockPenaltyPct")
	c.scale("ReceivedSlow", "receivedSlow", "IncomingSlowPct")
	c.scale("CorruptedBloodLoss", "incomingBleed", "CorruptedBloodLifeLoss")
	c.scale("ParryPoiseDecay", "stunDecay", "PoiseLossPerSecond")
	if c.flags["isBlocked"] {
		c.scale("BlockedKnockbackDistance", "knockbackMetres", "BlockedKnockbackMetres")
	}
	if c.has("SprintDiscipline") && c.flags["sprinting"] {
		s["SprintSpeedBonus"] = c.input("sprintBonus") / 2
		s["SprintHeavyStun"] = c.input("stunGain") * .35
	}
	if c.has("DotTransition") {
		factor := 1.5
		if c.flags["newDot"] {
			factor = .5
		}
		s["IncomingDotDPS"] = c.input("incomingDot") * factor
	}
	if c.has("EnemyCannotCrit") {
		s["EnemyCriticalChance"] = 0
	}
	if c.has("LowLifeRevenge") {
		s["EnemyCriticalBonus"] = 1.5 * c.input("enemyCritBonus")
	}
	if c.has("EnemyLeechImmune") {
		s["EnemyLifeLeeched"] = 0
	}
	c.thorns()
}

func (c clientScenario) beforeIncoming() {
	s := c.s
	if c.has("UniversalWard") {
		eligible := s["EstimatedPhysicalHitTaken"] + s["EstimatedChaosHitTaken"]
		s["WardExtraAbsorption"] = min(c.input("baseWard"), eligible)
	}
	if c.has("DeflectRecoupLife") && c.flags["deflectedHit"] {
		s["DeflectedLifeRecoup"] = s["EstimatedHitTaken"] * (1 - s["DeflectedDamagePrevented"]/100) * c.chance("DeflectRecoupLife")
	}
	if c.has("ArmourRecoup") {
		prevented := max(0, c.input("physicalHit")-s["EstimatedPhysicalHitTaken"])
		s["ShieldRecoupPerHit"] = .05 * prevented * configured(c.m, "enemyPower", 1)
	}

}

func (c clientScenario) ailments() {
	for _, name := range []string{"Freeze", "Ignite", "Shock", "Chill", "Poison", "Bleed", "CorruptedBlood", "Maim", "Hinder", "Electrocute", "LightStun", "Exposure", "Curse"} {
		immune := c.has(name+"Immune") || c.flags["deflectedHit"] && c.has("Deflected"+name+"Immune")
		damaging := name == "Ignite" || name == "Poison" || name == "Bleed"
		immune = immune || damaging && c.has("SingleDamagingAilment") && c.flags["hasDamagingAilment"]
		if name == "LightStun" && c.has("SprintDiscipline") {
			immune = true
		}
		cleansed := c.flags["manaFlaskUsed"] && c.has("ManaCleanse"+name) || c.flags["lifeFlaskUsed"] && c.has("LifeCleanse"+name)
		cleansed = cleansed || name == "Ignite" && (c.flags["warcrySkill"] || c.flags["hasWarcrySource"]) && c.has("WarcryCleanseIgnite") || damaging && c.flags["usingBanner"] && c.has("BannerCleanse")
		key := "Incoming" + name + "Duration"
		if name == "Poison" && c.flags["lifeFlaskUsed"] && c.has("FlaskRemovePoison") {
			cleansed = true
		}
		if immune || cleansed {
			c.s[key] = 0
			if name == "Exposure" {
				c.s["IncomingExposurePct"] = 0
			}
		} else {
			if c.m.Config["incomingDuration"].Value != "" {
				c.s[key] = c.apply(key, c.input("incomingDuration"))
			}
		}
	}
	if c.has("LightStunImmune") || c.has("SprintDiscipline") {
		c.s["ExpectedLightStuns"] = 0
	} else if c.has("StunAvoidance") || c.input("incomingHits") > 0 {
		c.s["ExpectedLightStuns"] = c.input("incomingHits") * (1 - c.chance("StunAvoidance"))
	}
	if c.input("selfCurses") > 0 {
		removed := math.Floor(c.input("baseChannelSeconds")/2) * c.base("ChannelCleanse")
		if c.flags["manaFlaskUsed"] && c.has("ManaCleanseCurse") {
			removed++
		}
		c.s["RemainingCurses"] = max(0, c.input("selfCurses")-removed)
	}
	if c.has("ReflectIgnite") && !c.has("IgniteImmune") && !(c.has("SingleDamagingAilment") && c.flags["hasDamagingAilment"]) {
		c.s["SelfIgniteSeconds"] = c.apply("IncomingIgniteDuration", c.s["IgniteDuration"])
	}
	if c.has("ReflectBlind") && c.flags["enemyBlinded"] && !c.has("BlindImmune") {
		c.s["SelfBlindSeconds"] = c.input("incomingDuration")
	}
}

func (c clientScenario) attack() {
	s := c.s
	if c.input("baseCurseDelay") > 0 || c.has("ExtraCurse") || c.has("CurseDelay") {
		s["CurseActivationSeconds"] = curseDelay(c.mods, c.input("baseCurseDelay"))
		s["CurseLimit"] = configured(c.m, "baseLimit", 1) + c.base("ExtraCurse")
	}
	if c.has("PermanentPinnedCurse") {
		pin := max(0, configured(c.m, "pinSeconds", c.seconds))
		delay := s["CurseActivationSeconds"]
		s["CurseActiveSeconds"] = max(max(0, pin-delay), c.input("baseCurseDuration"))
	}
	c.scale("CurseEffect", "baseCurseMagnitude", "CurseMagnitude")
	c.scale("DazeDuration", "baseDazeSeconds", "DazeSeconds")
	if c.m.Config["enemyRegen"].Value != "" {
		s["EnemyLifePerSecond"] = c.apply("EnemyLifeRegeneration", c.input("enemyRegen"))
	}
	if c.has("NoEnemyRegen") {
		s["EnemyLifePerSecond"] = 0
	}
	if c.has("StopEnemyRecharge") {
		s["EnemyShieldPerSecond"] = 0
	}
	if c.has("PinDisable") {
		s["EnemyActionsDuringPin"] = 0
	}
	if c.has("HauntByShade") && c.m.Config["shadeDistance"].Value != "" {
		s["HauntedSeconds"] = 0
		if c.input("shadeDistance") <= 2 {
			s["HauntedSeconds"] = c.seconds
		}
	}
	if c.has("MarkBlind") && c.flags["markedNearby"] {
		s["NearbyBlindedSeconds"] = c.seconds
	}
	if c.has("PhysicalCritPin") {
		s["PinSourceDamage"] = s["PhysicalAverage"] * s["CritChance"] / 100
	}
	if c.has("ProjectilePin") {
		s["PinSourceDamage"] = s["AverageDamage"]
	}
	if c.has("GroundElectrocute") {
		s["ElectrocuteSourceDamage"] = s["LightningAverage"]
	}
	if c.has("CritStunBuildup") && c.input("baseHits") > 0 {
		s["ExpectedStunBuildup"] = s["RotationHeavyStunPerSecond"] * c.seconds / c.input("baseHits")
	}
	if c.has("StaffKnockback") {
		s["ExpectedKnockbacks"] = c.input("baseHits") * s["CritChance"] / 100
	}
	if c.flags["areaSkill"] {
		c.events("AreaKnockbackChance", "baseHits", "ExpectedAreaKnockbacks")
	}
	c.scale("ParryRange", "baseParryRange", "ParryRangeMetres")
	if c.flags["sword"] {
		c.scale("SwordStrikeRange", "baseMeleeRange", "StrikeRangeMetres")
	}
	c.culling()
	if c.has("Decimating") && c.flags["openingBlow"] {
		life := configured(c.m, "enemyCurrentLife", c.input("enemyMaxLife"))
		s["OpeningLifeRemovedMin"] = life * .05
		s["OpeningLifeRemovedMax"] = life * .30
	}
	if c.has("MarkWeakness") && c.flags["markedConsumed"] {
		s["CriticalWeaknessAfterMark"] = min(10, c.base("MarkWeakness")+c.input("criticalWeakness"))
	}
	if c.has("BleedBloodGround") {
		s["BloodGroundDPS"] = c.input("baseBloodDot") * max(0, 1+c.mods.Resolve("BleedMagnitude", nil).Increased/100)
	}
	if c.has("BloodFever") && c.flags["ownBloodGround"] {
		s["BloodFeverLifePerSecond"] = c.input("enemyMaxLife") * c.base("BloodFever") / 100
	}
}

func (c clientScenario) projectiles() {
	s := c.s
	if c.flags["projectileSkill"] {
		count := configured(c.m, "baseProjectileCount", 1) + c.base("AdditionalProjectiles")
		chance := c.base("ExtraProjectileChance")
		if (c.flags["bow"] || c.flags["bowSkill"]) && c.flags["attackSkill"] {
			chance += c.base("BowExtraProjectileChance")
			s["ArrowPierces"] = c.input("pierceCount") + c.base("ArrowPierce")
		}
		if c.flags["fragmentSkill"] {
			count += c.base("FragmentProjectiles")
		}
		count += chance/100 + 2*c.chance("MovingPair")
		if c.flags["dagger"] && c.flags["attackSkill"] {
			count *= 1 + c.chance("DoubleDaggerProjectileChance")
		}
		if c.m.Config["baseProjectileCount"].Value != "" || chance > 0 || c.has("MovingPair") || c.has("FragmentProjectiles") || c.has("DoubleDaggerProjectileChance") {
			s["ExpectedProjectiles"] = count
		}
		if c.flags["forkingProjectile"] {
			s["ExpectedForkProjectiles"] = 2 + c.chance("ForkAdditionalChance")
		}
		if c.has("PierceBroken") {
			s["PierceOnBrokenArmour"] = c.chance("PierceBroken") * c.input("baseHits")
		}
	}
	if c.flags["lightningSkill"] && (c.input("baseChains") > 0 || c.has("LightningChainChance")) {
		s["ExpectedChains"] = c.input("baseChains") + c.chance("LightningChainChance")
	}
	if c.has("ChainCount") || c.has("InitialChain") {
		base := max(c.input("baseChains"), s["ExpectedChains"]) + s["AdditionalChains"]
		s["ExpectedChains"] = max(c.base("InitialChain"), c.apply("ChainCount", base))
	}
	if c.flags["fragmentSkill"] || c.flags["hasFragmentSource"] {
		s["ExpectedFragmentProjectiles"] = configured(c.m, "baseProjectileCount", 1) + c.base("FragmentProjectiles")
		c.scale("FragmentDetonationTime", "fuseSeconds", "FragmentDetonationSeconds")
		if c.input("fuseSeconds") > 0 || c.has("IceFragmentDoubleChance") {
			s["ExpectedFragmentDetonations"] = 1 + c.chance("IceFragmentDoubleChance")
		}
	}
	if c.flags["fissureSkill"] && (c.input("baseBranches") > 0 || c.has("FissureChance") || c.has("FissureBranchChance") || c.has("OvergrownTotem")) {
		count := 1 + c.base("FissureChance")/100
		branches := c.input("baseBranches") + c.base("FissureBranchChance")/100
		if c.flags["overgrown"] && c.has("OvergrownTotem") {
			branches++
		}
		s["ExpectedFissures"] = count
		s["ExpectedBranches"] = branches * count
	}
	if c.has("JaggedRadius") {
		s["JaggedGroundArea"] = math.Pi * math.Pow(c.base("JaggedRadius"), 2) * c.apply("GroundArea", 1)
	}
	if c.input("groundRadius") > 0 || c.has("GroundArea") {
		s["GroundRadius"] = c.input("groundRadius") * math.Sqrt(c.apply("GroundArea", 1))
	}
	if c.flags["createssanddiskSkill"] {
		c.scale("SandDiskTravel", "sandDistance", "SandTravelMetres")
	}
	if c.flags["hazardSkill"] || c.flags["hasHazardSource"] {
		c.scale("HazardSlowMagnitude", "hazardSlow", "HazardSlowPct")
	}
	if c.input("baseImmobilisation") > 0 || c.has("ImmobilisationBuildup") || c.has("BallistaImmobilisation") || c.has("HazardImmobilisation") {
		value := c.mods.Resolve("ImmobilisationBuildup", nil)
		if c.flags["ballistaSkill"] || c.flags["hasTotemsAreBallistaeSource"] {
			value.Increased += c.mods.Resolve("BallistaImmobilisation", nil).Increased
		}
		if c.flags["hazardSkill"] || c.flags["hasHazardSource"] {
			value.Increased += c.mods.Resolve("HazardImmobilisation", nil).Increased
		}
		s["ImmobilisationPerHit"] = value.Apply(c.input("baseImmobilisation"), modifier.Exact)
	}
}

func (c clientScenario) objects() {
	s := c.s
	for _, rule := range []struct{ key, field, result string }{
		{"FissureLimit", "baseLimit", "MaxFissures"}, {"OrbLimit", "baseLimit", "MaxOrbs"},
		{"TemporaryMinionLimit", "baseLimit", "MaxTemporaryMinions"}, {"InfernalHoundLimit", "baseLimit", "MaxHounds"},
		{"BuriedBladeLimit", "baseBladeLimit", "MaxBuriedBlades"}, {"PuppetMasterLimit", "basePuppetLimit", "MaxPuppetStacks"},
		{"InfusionLimit", "baseInfusionLimit", "MaxInfusions"},
	} {
		c.scale(rule.key, rule.field, rule.result)
	}
	c.scale("PuppetMasterDuration", "basePuppetDuration", "PuppetStackSeconds")
	c.scale("IceCrystalLife", "baseIceLife", "CrystalHitPoints")
	c.scale("OfferingLife", "baseOfferingLife", "OfferingHitPoints")
	if c.input("baseOfferingEffect") > 0 || c.has("OfferingEffect") || c.has("SelfOffering") {
		key := "MinionOfferingBonus"
		if c.has("SelfOffering") {
			key = "PlayerOfferingBonus"
		}
		s[key] = c.apply("OfferingEffect", c.input("baseOfferingEffect"))
	}
	if c.input("baseTotemLimit") > 0 || c.has("DoubleTotems") || c.has("MeleeTotemLimit") || c.has("BallistaLimit") {
		n := configured(c.m, "baseTotemLimit", 1)
		if c.flags["ballistaSkill"] || c.flags["hasTotemsAreBallistaeSource"] {
			n += c.base("BallistaLimit")
		}
		if c.flags["meleeTotem"] {
			n += c.base("MeleeTotemLimit")
		}
		if c.has("DoubleTotems") {
			n *= 2
		}
		s["MaximumTotems"] = n
	}
	c.scale("TotemPlacementRange", "baseTotemRange", "PlacementRangeMetres")
	if c.input("baseTotemSpeed") > 0 {
		s["TotemActionSpeedPct"] = c.input("baseTotemSpeed")
	}
	if c.has("TotemSpeedFloor") {
		s["TotemActionSpeedPct"] = max(100, c.input("baseTotemSpeed"))
	}
	if c.has("TotemInvulnerable") && c.input("totemAge") < 4 && c.input("initialTotemLife") > 0 {
		s["TotemLifeAfterHit"] = max(1, c.input("initialTotemLife")-c.input("minionHitSize"))
	}
	if c.has("TotemOnslaughtDelay") && (c.flags["hasTotem"] || c.input("summonedTotems") > 0) {
		s["TotemOnslaughtSeconds"] = max(0, c.seconds-max(0, c.base("TotemOnslaughtDelay")-c.input("totemAge")))
	}
	c.scale("TotemStunBuildup", "stunGain", "TotemStunPerHit")
	if c.has("RavenousSeconds") {
		rate := c.input("minionHitsRate")
		if rate > 0 {
			hits := math.Floor(rate * c.seconds)
			step := 1 / rate
			duration := c.base("RavenousSeconds")
			active := max(0, hits-1)*min(step, duration) + min(duration, max(0, c.seconds-step*hits))
			if hits > 0 {
				s["RavenousUptime"] = active / c.seconds
			}
		}
	}
	if c.input("baseTempestDurability") > 0 {
		s["TempestTotalDurability"] = c.input("baseTempestDurability")
		s["TempestsCreated"] = 1
	}
	if c.has("TripleTempest") {
		s["TempestTotalDurability"] = 3 * .6 * c.input("baseTempestDurability")
		s["TempestsCreated"] = 3
		s["TempestProjectileCopies"] = 0
	}
	if c.has("TempestSlam") {
		s["IcySlamTriggers"] = c.input("tempestBreaks")
	}
	if c.has("PeriodicFissure") || c.has("WarcryFissure") {
		s["FissureAftershocks"] = math.Floor(c.seconds/4)*c.base("PeriodicFissure") + c.input("warcryUses")*c.base("WarcryFissure")
	}
	if c.has("SoaringGroundSeconds") && c.flags["usingOwl"] {
		s["SoaringGroundUptime"] = min(1, c.input("baseHits")*c.base("SoaringGroundSeconds")/c.seconds)
	}
}

func (c clientScenario) summons() {
	s := c.s
	life := c.apply("MinionLife", c.input("minionLifeBase"))
	hit := c.input("minionHitSize")
	for _, element := range []string{"Fire", "Lightning", "Cold"} {
		key := "Minion" + element + "Resist"
		if hit > 0 || c.has(key) || c.has(key+"Max") {
			raw := configured(c.m, "minionBaseResist", 0) + c.base(key)
			resist := min(90, 75+c.base(key+"Max"), raw)
			s["Minion"+element+"HitTaken"] = hit * (1 - resist/100)
			s[key+"Effective"] = resist
		}
	}
	if hit > 0 || c.has("MinionPhysicalReduction") {
		s["MinionPhysicalTaken"] = hit * (1 - min(.9, c.chance("MinionPhysicalReduction")))
	}
	if c.has("MinionRecoup") {
		s["MinionRecoupPerHit"] = hit * c.chance("MinionRecoup")
	}
	if c.has("MinionLifeAsShield") {
		s["MinionShield"] = life * c.chance("MinionLifeAsShield")
	}
	if c.has("MinionLifeRegenPct") {
		s["MinionLifePerSecond"] = life * c.base("MinionLifeRegenPct") / 100
	}
	c.scale("MinionEvasion", "minionEvasionBase", "MinionEvasionRating")
	c.rate("MinionReviveSpeed", "minionReviveSeconds", "MinionReviveSeconds")
	if c.input("minionCooldownSeconds") > 0 {
		cooldown := c.mods.Resolve("MinionCooldown", nil)
		if c.flags["commandSkill"] {
			cooldown.Increased += c.mods.Resolve("MinionCommandCooldown", nil).Increased
		}
		s["MinionCooldownSeconds"] = c.input("minionCooldownSeconds") / max(.01, cooldown.Apply(1, modifier.Exact))
	}
	c.scale("MinionCommandDamage", "baseCommandDamage", "CommandHitDamage")
	if c.has("MinionWither") {
		s["MinionWitheredStacks"] = min(clientmeta.Ailments().WitherLimit, 4*c.input("minionHitsRate")*c.chance("MinionWither"))
	}
	if c.has("CompanionPoisonChance") {
		s["CompanionPoisonsPerSecond"] = c.chance("CompanionPoisonChance") * c.input("minionHitsRate")
	}
	if c.input("companionStrength") > 0 {
		s["CompanionStrength"] = c.input("companionStrength")
	}
	if c.has("CompanionInheritStrength") {
		s["CompanionStrength"] = s["Str"] + c.input("companionStrength")
	}
	if c.input("baseCompanionDamage") > 0 || c.has("CompanionWeaponDamage") {
		avg := s["CompanionWeaponBase"]
		s["CompanionAttackHit"] = c.input("baseCompanionDamage") + avg*c.chance("CompanionWeaponDamage")
	}
	if c.has("CompanionFlask") && c.flags["lowCompanion"] {
		s["CompanionFlaskRecovery"] = s["LifeFlaskAmount"]
	}
	if c.input("stagLeaps") > 0 || c.has("StagDamage") {
		s["StagHit"] = c.apply("StagDamageFactor", c.input("minionSpecialDamage"))
	}
	if c.input("stagLeaps") > 0 || c.has("StagShock") {
		s["StagShockPct"] = c.apply("StagShockFactor", c.input("baseShockEffect"))
	}
	if c.has("StagLeap") && c.m.Config["stagAngle"].Value != "" {
		s["StagDirectedLeaps"] = 0
		if c.input("stagAngle") <= c.base("StagLeap")/2 {
			s["StagDirectedLeaps"] = c.input("stagLeaps")
		}
	}
	if c.has("TrainingPerHit") {
		s["KeeperTrainingStacks"] = min(c.base("TrainingLimit"), c.strikes("meleeHits")*c.base("TrainingPerHit"))
		s["KeeperChaosGainPct"] = s["KeeperTrainingStacks"] * c.base("TrainingChaos")
	}
	if c.has("Phylactery") && c.flags["usingBasicJewel"] {
		s["PhylacteryBonus"] = c.apply("PhylacteryEffect", c.input("basePhylacteryBonus"))
	}
}

func (c clientScenario) buffs() {
	s := c.s
	if c.flags["usingBanner"] {
		s["PlayerBannerBonus"] = c.apply("BannerAuraMagnitude", c.input("baseBannerMagnitude"))
		s["AllyBannerBonus"] = s["PlayerBannerBonus"]
		if c.has("SelfAura") {
			s["AllyBannerBonus"] = 0
		}
	}
	if c.flags["usingBanner"] {
		s["BannerBuffSeconds"] = min(c.seconds, c.input("baseBannerDuration")+c.base("BannerLingerSeconds"))
	}
	if c.has("AlternateSlam") {
		s["BoostedSlams"] = math.Floor(c.input("slamUses") / 2)
	}
	if c.has("AncestralWindow") && c.flags["rareStun"] {
		s["RemainingBoostWindow"] = max(0, c.base("AncestralWindow")-c.input("stunElapsed"))
	}
	if c.has("IntimidateChance") || c.has("IntimidateEffect") {
		s["IntimidatedProbability"] = 1 - math.Pow(1-c.chance("IntimidateChance"), c.input("baseBoostHits"))
		s["IntimidateMagnitude"] = c.apply("IntimidateEffect", 10)
	}
	if c.has("SurgeOnCrit") {
		if c.m.Config["baseCritHits"].Value != "" {
			s["ArcaneSurgeProbability"] = 1 - math.Pow(1-c.chance("SurgeOnCrit"), c.input("baseCritHits"))
		} else if v, ok := c.observed["surgeChance"]; ok {
			s["ArcaneSurgeProbability"] = v
		}
	}
	if c.has("CommandArchonChance") {
		s["ArchonProbability"] = 1 - math.Pow(1-c.chance("CommandArchonChance"), c.input("baseCommands"))
	}
	c.archonTriggers()
	if c.has("ShrineSeconds") && c.flags["honourbound"] {
		s["ShrineActiveSeconds"] = min(c.seconds, c.base("ShrineSeconds"))
	}
	if c.has("TheopolisSeconds") && c.flags["onBloodStance"] {
		s["TheopolisRemaining"] = max(0, c.base("TheopolisSeconds")-c.input("baseStanceTime"))
	}
	if c.has("SarnSeconds") && c.flags["onSandStance"] {
		s["SarnRemaining"] = max(0, c.base("SarnSeconds")-c.input("baseStanceTime"))
	}
	if c.has("OvergrownTotem") && c.flags["overgrown"] && c.flags["slamSkill"] {
		s["ExpectedTotemAftershocks"] = .25 * c.input("slamUses")
	}
	if c.has("CryDebilitate") {
		s["DebilitatedEnemies"] = c.input("warcryEnemies") * c.input("warcryUses")
		if c.input("warcryEnemies") > 0 {
			s["DebilitateSeconds"] = min(c.seconds, c.input("warcryUses"))
		}
	}
	if c.has("ExtraEmpower") {
		s["ExtraEmpoweredAttacks"] = c.input("warcryUses") * 3 * c.chance("ExtraEmpower")
	}
	if c.has("FlaskOvergrow") && c.flags["flaskUsed"] {
		s["OvergrownPlants"] = c.input("plantsNearby")
	}
	if c.has("Embankment") {
		s["EmbankmentAuras"] = c.input("nearTotems")
	}
	if c.has("EndWisp") && c.flags["usingWisp"] {
		s["WispsAfterStampede"] = 1 + c.input("existingWisps")
	}
	if c.has("EruptionForged") {
		c.events("EruptionForged", "eruptionHits", "ExpectedForgedGrants")
	}
}

func (c clientScenario) sustain() {
	s := c.s
	if c.has("ManaFlaskLife") && c.flags["manaFlaskUsed"] {
		s["ManaFlaskLifeRecovery"] += s["Life"] * c.chance("ManaFlaskLife")
	}
	if c.has("LifeFlaskRage") && c.flags["lifeFlaskUsed"] {
		s["RageAfterLifeFlask"] = min(30+c.base("MaxRageBonus"), c.input("currentRage")+c.base("LifeFlaskRage"))
	}
	if c.has("StunRegen") && c.flags["stunned"] {
		s["LifeInSecondAfterStun"] = s["Life"] * c.chance("StunRegen")
	}
	if c.has("LifeOnHeavyStun") && c.flags["rareStun"] {
		s["LifeOnHeavyStun"] = s["Life"] * c.chance("LifeOnHeavyStun")
	}
	if c.flags["usingBanner"] && (c.has("LifeOnBanner") || c.has("ManaOnBanner")) {
		s["BannerLifeRecovery"] = s["Life"] * c.chance("LifeOnBanner")
		s["BannerManaRecovery"] = s["Mana"] * c.chance("ManaOnBanner")
	}
	if c.has("HumanRageHeal") && c.flags["humanRecently"] {
		s["LifeOnReturn"] = s["Life"] * c.input("currentRage") * c.chance("HumanRageHeal")
		s["RageOnReturn"] = 0
	}
	if c.has("ManaCharmCost") && c.flags["flagCharmed"] && !c.has("NoCharm") {
		s["ManaPerCharm"] = s["Mana"] * c.chance("ManaCharmCost")
	}
	if c.flags["flagCharmed"] || c.has("CharmRepeat") || c.has("NoCharm") {
		s["ExpectedCharmActivations"] = 1 + c.chance("CharmRepeat")
		if c.has("NoCharm") {
			s["ExpectedCharmActivations"] = 0
		}
	}
	if c.input("baseDefiler") > 0 || c.has("CorpseDefiler") || c.has("LoseDefiler") || c.has("ConsumeDefiler") || c.has("MaxBones") || c.has("BoneGainChance") {
		gained := min(c.input("baseCorpseCount"), math.Floor(c.seconds/3)*c.base("CorpseDefiler"))
		lost := c.base("ConsumeDefiler") + c.base("LoseDefiler")*c.input("physicalHitsTaken")
		if c.flags["rareOrUnique"] {
			gained += c.input("baseHits") * c.chance("BoneGainChance")
		}
		s["DefilerRemaining"] = min(10+c.base("MaxBones"), max(0, c.input("baseDefiler")+gained-lost))
	}
	if c.has("CollectOnBreak") && c.flags["stealthBrokenRecently"] {
		s["RemnantsCollected"] = c.input("remnantsNearby")
	}
	if c.input("baseDarkness") > 0 || c.input("initialDarkness") > 0 || c.has("DarknessRegen") {
		start := configured(c.m, "initialDarkness", c.input("baseDarkness"))
		s["DarknessAfterRegen"] = min(darknessLimit(c.mods), start+c.seconds*c.base("DarknessRegen"))
	}
	if c.has("DarkguardPerRemnant") {
		s["ShadowcloakGain"] = c.base("DarkguardPerRemnant") * c.input("remnantsNearby")
	}
	if c.has("SatiatedInterval") {
		s["SatiatedGained"] = min(10, math.Floor(c.input("baseBloodSeconds")/c.base("SatiatedInterval")))
	}
	if c.has("VaalPact") || c.has("LockLife") {
		for _, k := range []string{"LifeRecoveryOnKill", "ManaFlaskLifeRecovery", "LifeInSecondAfterStun", "LifeOnHeavyStun", "LifeOnReturn", "BannerLifeRecovery", "LifeOnKill"} {
			delete(s, k)
		}
	}
}

func (c clientScenario) kills() {
	s := c.s
	count := max(0, configured(c.m, "baseKills", c.input("trapKillsPerSecond")*c.seconds))
	life := c.input("killLife")
	for _, v := range []struct {
		name, condition, element string
		fraction                 float64
	}{
		{"BloodExplosion", "killBlood", "Physical", .1}, {"TotemExplosion", "killByTotem", "Fire", .25},
		{"BurningExplosion", "enemyBurning", "Fire", .1}, {"EmpoweredExplosion", "empoweredAttack", "Fire", .1},
	} {
		if c.has(v.name) && c.flags[v.condition] {
			n := count * c.chance(v.name)
			s[v.name+"Count"] = n
			s["Nearby"+v.element+"ExplosionDamage"] += n * life * v.fraction
		}
	}
	if c.has("PowerKillstreak") {
		s["KillstreakGained"] = c.input("basePowerKills") * c.base("PowerKillstreak")
	}
	if c.has("AxeOnslaught") {
		s["OnslaughtKillProbability"] = 1 - math.Pow(1-c.chance("AxeOnslaught"), count)
	}
	if c.has("CompanionOnslaughtOnKill") {
		s["CompanionOnslaughtProbability"] = 1 - math.Pow(1-c.chance("CompanionOnslaughtOnKill"), c.input("companionKills"))
	}
	if c.has("BoostedOnslaught") {
		if count >= 1 {
			s["BoostedOnslaughtSeconds"] = (count - 1) * min(c.seconds/count, c.base("BoostedOnslaught"))
		}
	}
	if c.has("RageOnKill") {
		s["RageFromKills"] = count * c.base("RageOnKill")
	}
	if c.has("IgniteSpread") && c.input("nearIgniteSeconds") >= .5 && c.m.Config["spreadDistance"].Value != "" && c.input("spreadDistance") <= 1.5 {
		s["IgniteSpreadRemaining"] = max(0, s["IgniteDuration"]-.5)
	}
}

func (c clientScenario) charges() {
	s := c.s
	if c.has("AllyRageRegen") {
		s["AllyRageRestored"] = c.seconds * c.base("AllyRageRegen")
	}
	if c.has("RageOnTotem") {
		s["RageFromTotems"] = c.input("summonedTotems") * c.base("RageOnTotem")
	}
	if (c.input("powerCharges") > 0 || c.has("PowerOnInfusion")) && c.flags["infusionUsed"] {
		s["PowerChargesAfterInfusion"] = min(clientmeta.Recovery().ChargeLimit+c.base("MaxPowerCharges"), c.input("powerCharges")+c.base("PowerOnInfusion"))
	}
	if (c.input("enduranceCharges") > 0 || c.has("EnduranceOnStun")) && c.flags["rareStun"] {
		s["EnduranceChargesAfterStun"] = min(clientmeta.Recovery().ChargeLimit+c.base("MaxEnduranceCharges"), c.input("enduranceCharges")+c.base("EnduranceOnStun"))
	}
	if c.input("baseInfusions") > 0 || c.has("AdditionalInfusionChance") {
		s["ExpectedInfusions"] = c.input("baseInfusions") * (1 + c.chance("AdditionalInfusionChance"))
	}
	if c.has("RotateInfusion") {
		s["FireRemnants"] = c.input("coldRemnants")
		s["ColdRemnants"] = c.input("lightningRemnants")
		s["LightningRemnants"] = c.input("fireRemnants")
	}
	if c.has("ReapplyShock") {
		s["ExpectedReappliedShocks"] = c.input("baseShocks") * c.chance("ReapplyShock")
	}
	if c.input("spentGlory") > 0 || c.has("RetainGloryChance") {
		s["ExpectedGloryCost"] = c.input("spentGlory") * (1 - c.chance("RetainGloryChance"))
	}
	if c.has("BannerRefund") && c.flags["usingBanner"] && c.input("baseBannerDuration") > 0 && c.input("baseBannerDuration") <= c.seconds {
		s["BannerGloryReturned"] = c.chance("BannerRefund") * c.input("baseBannerCost")
	}
	c.glory()
	c.scale("AllyGloryGeneration", "baseGlory", "AllyGloryGenerated")
	if c.input("baseCombo") > 0 || c.has("ComboOnAttack") || c.has("CrossSetCombo") || c.has("ComboGainChance") {
		s["ComboAfterSeries"] = c.input("baseCombo") + c.strikes("attackHits")*c.base("ComboOnAttack") + c.input("comboOther")*c.base("CrossSetCombo") + c.strikes("attackHits")*c.chance("ComboGainChance")
	}
	if c.input("conduitUses") > 0 || c.has("TwinConduit") || c.has("ConduitStrike") || c.has("BrinerotChain") {
		s["ConduitsCreated"] = c.input("conduitUses") * (1 + c.base("TwinConduit"))
		s["BrinerotArcContacts"] = (c.input("brinerotArcs") + c.input("strikesInConduit")*c.base("ConduitStrike")) * (1 + c.input("baseChains") + c.base("BrinerotChain"))
	}
}

func (c clientScenario) culling() {
	hit := c.has("Cull") || c.has("CullingStrike") || c.has("StunCull") && c.flags["triggeredStun"]
	pct := c.s["CullThresholdPct"]
	if !hit && pct <= 0 && !c.has("CullThreshold") && !c.has("OfferingCull") {
		return
	}
	base := cullThreshold(c.m)
	if base == 35 && c.flags["enemyMagic"] {
		base = 20
	}
	life := c.input("enemyMaxLife") / 100
	threshold := life * min(100, c.apply("CullThreshold", base))
	c.s["PotentialCullLifeThreshold"] = threshold
	if pct > 0 {
		c.s["CullLifeThreshold"] = life * min(100, pct)
	} else if hit {
		c.s["CullLifeThreshold"] = threshold
	}
	if c.has("OfferingCull") && c.m.Config["enemyCurrentLife"].Value != "" && c.input("enemyCurrentLife") <= threshold {
		c.s["OfferingConsumedLife"] = c.input("enemyCurrentLife")
	}
}

// Берём события завершившейся ротации. Явно заданная серия, в том числе
// нулевая, имеет приоритет и не меняет исходный документ сборки.
func (c *clientScenario) observe(groups []*damageGroup) {
	if _, ok := c.s["RotationManaSpent"]; !ok && len(groups) == 0 {
		return
	}
	a := map[string]float64{"baseSpentMana": c.s["RotationManaSpent"], "baseCommands": c.s["MinionCommands"]}
	c.observed = a
	surge := c.chance("SurgeOnCrit")
	noSurge := 1.0
	for _, g := range groups {
		if g.minion {
			a["minionHitsRate"] += g.minionHitRate()
			continue
		}
		if clientmeta.HasTag(g.id, "Warcry") || g.charge.Kind == "warcry" {
			a["warcryUses"] += g.uses
		}
		if c.s["MinionCommands"] == 0 && clientmeta.HasTag(g.id, "CommandsMinions") {
			a["baseCommands"] += g.uses
		}
		if !g.automatic && clientmeta.HasTag(g.id, "Slam") {
			a["slamUses"] += g.uses
		}
		if g.strikes <= 0 {
			continue
		}
		attempts := g.strikes * max(1, g.damage.Target.HitsPerUse)
		chance := 1.0
		if pct, ok := g.damage.Stats["HitChance"]; ok {
			chance = min(1, max(0, pct/100))
		}
		hits := attempts * chance
		if g.index == c.m.MainGroup {
			a["baseHits"] += hits
		}
		if g.damage.Stats["AttackDamagePct"] > 0 || clientmeta.HasTag(g.id, "Attack") {
			a["attackHits"] += hits
			if clientmeta.HasTag(g.id, "Melee") {
				a["meleeHits"] += hits
			}
		}
		// Вероятность хотя бы одного срабатывания с учётом промахов.
		crit := min(1, max(0, g.damage.Stats["CritChance"]/100))
		noSurge *= math.Pow(1-chance*crit*surge, attempts)
	}
	a["surgeChance"] = 1 - noSurge
}

func (c clientScenario) strikes(key string) float64 {
	return max(0, configured(c.m, "baseHits", c.observed[key]))
}

// Все источники славы объединяются до округления. За неполные две
// секунды периодические источники ничего не дают.
func (c clientScenario) glory() {
	tick := c.gloryTick()
	kill, boost := c.base("GloryPerKill"), c.base("GloryOnBoost")
	if tick == 0 && kill == 0 && boost == 0 {
		return
	}
	kills := math.Floor(max(0, configured(c.m, "baseKills", c.seconds*c.input("trapKillsPerSecond"))) + 1e-9)
	raw := math.Floor(c.seconds/2)*tick + kills*kill + c.input("boostedUses")*boost
	c.s["GloryGenerated"] = math.Floor(c.apply("GloryGeneration", raw))
}

func (c clientScenario) gloryTick() float64 {
	return 2*c.base("GloryPerSecond") + c.base("GloryPerTick") + c.base("GloryPerRare")*c.input("nearRareCount")
}

// Без времени отдельных трат можно оценить только верхнюю границу
// срабатываний при полной длительности эффекта. В ротации считаем события.
func (c clientScenario) archonTriggers() {
	s := c.s
	recharge := c.has("RechargeArchon") && c.flags["shieldRechargeStarted"]
	if recharge {
		count, known := s["ArchonFromRecharge"]
		if !known && !c.flags["archon"] {
			count = 1
		}
		s["RechargeArchonTriggers"] = count
	}
	if !c.has("ManaArchon") || s["Mana"] <= 0 {
		return
	}
	if c.m.Config["baseSpentMana"].Value == "" && (len(c.observed) == 0 || s["RotationSeconds"] > 0) {
		s["ManaArchonTriggers"] = s["ArchonFromMana"]
		return
	}
	var w combatWindows
	w.enableArchon(c.mods, c.flags["archon"] || recharge)
	progress := min(s["Mana"], c.input("manaSpentTowardArchon"))
	s["ManaArchonThresholds"] = math.Floor((progress + c.input("baseSpentMana")) / s["Mana"])
	cycles := math.Ceil(max(0, c.seconds-w.ready) / (w.archonDuration + w.recovery))
	s["ManaArchonTriggers"] = min(cycles, s["ManaArchonThresholds"])
}
