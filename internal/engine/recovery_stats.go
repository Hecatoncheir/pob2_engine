package engine

import (
	"fmt"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

func passiveStats(r *calculation.Result) {
	s := r.Stats
	for _, key := range []string{
		"LifeBeforeHitPct", "RageWhenHit", "AggravateOnAttack", "WindBladeOnDisk", "ManaFlaskGuardDuration", "OverflowLeech", "FreshDeflect", "RageDeferral", "Unravelling", "ChaosIgnite", "ChaosShock", "ChaosFreeze", "ElementalExpression", "RageCost", "NoRageLoss", "InevitableCritical", "CultureChoice",
		"TotemPhysicalReduction", "RageOnIgnite", "DecaySpreadPct", "CompanionChaosResist",
		"CompanionElementalResist", "MinionElementalResist", "MinionMaxElementalResist", "MinionChaosResist",
		"ThornsCritChance", "ColdInfusionLimit", "AllyAccuracy", "PuppetStackChance",
		"AllyWeaponDamagePct", "TotemLifeRegenPct", "BannerGloryPerSecond",
		"UnpinMaimSeconds", "OfferingProtectionSeconds", "InfiniteCurseDuration", "ExtraCurse", "StaffFocus", "PinnedCannotCrit",
		"IntimidateOnKill", "ExtraParriedSeconds", "VampiricInterval", "ArmourMovementImmune", "DodgeDistanceBonus", "AftershockChance", "RepeatFinalStrike", "SpectralImpalePct", "SpectralRadius", "TeachingLimit", "TeachingTimeout",
		"BloodLossLeechPct", "PhasedDelay", "PhasedPct", "WarriorStart", "SorceressStart",
		"HelmetRuneSockets", "BodyRuneSockets", "GlovesRuneSockets", "BootsRuneSockets", "SoulContracts",
		"ProsperoCoinLimit", "UmbralPerSkeleton", "ApparitionOnCast", "DeferredLifePct",
		"DeferredLifeSeconds", "TotemIntercept", "AdaptationLimit", "AdaptationReduction",
		"SpellSacrificePct", "ExtraInfusion", "UniqueBeastLimit", "StrikeSplash", "ShockGroundChance",
		"ChillGroundChance", "AttackRepeatChance", "SpellRepeatChance", "CascadeChance",
		"TotemNeedsProjectile", "CullingStrike", "CrushingBlows", "CorruptedBloodImmune", "ChillImmune", "FreezeImmune",
		"LifeFlaskPersists", "LifeFlaskNoQueue", "ExtraCombo", "TotemDeathDelay", "ExtraRing",
		"ShapeshiftIntimidate", "HigherManaFirst", "ReaperPerPower", "CurseExplosionChance",
		"SharedFlaskRecovery", "ExtraFissureBranches", "CurseHinder", "UnaffectedBySlows",
		"ExtraInventorySlots", "WarcryEmpowerLimit", "JadePerSecond", "GloryPerSecond", "GloryPerKill",
		"ChillSlowLimit", "ChillLimit", "ShockLimit", "ExtraCooldownUses", "LifePerStunPct",
		"LifeOnRevivePct", "FlaskGuardDuration", "BlockedGuardDuration", "CharmSlots",
		"CharmChargesPerSecond", "CompanionColdGain", "TotemLimit", "FireInfusionLimit", "PresenceSlow",
		"LifeRemnantsGranted", "NormalBodyOnly", "DamagingAilmentUnaffected", "IntimidateSeconds",
		"RageDelay", "RegenReductionPerImpale", "LifeOnKillPct", "ManaGainKillPct", "MeleeRange",
		"AdditionalProjectiles", "ManaOnCriticalKill", "MaxRageBonus", "MeleeRage", "OpeningLife",
		"TotemElementalResist", "SealFrequency", "LifePerMinionDeathPct", "ExtraImpaleChance",
	} {
		if value := r.Modifiers.Resolve(key, nil); value.Known {
			s[key] = value.Base
		}
	}
	for _, key := range []string{
		"ShockSpreadChance", "ImmediateOvergrowChance", "ManaFlaskInfusionChance", "SaveCharmCharge",
		"PreserveCorpseChance",
		"AttackMaim", "AdditionalChainChance", "KnockbackBleeding", "PreserveInfusion",
		"SpellProjectilePairChance", "MaimOnBleed", "ForkChance", "SpellHinderChance", "PierceChance",
		"TerrainChainChance", "SaveFlaskCharge", "FullLifeOnKillChance",
	} {
		if value := r.Modifiers.Resolve(key, nil); value.Known {
			s[key] = min(100, max(0, value.Base))
		}
	}
	for _, key := range []string{
		"CharmChargesUsed", "SandDiskArea", "SandDiskTravel", "MinionStunBuildup",
		"MinionDuration", "IncomingShockDuration", "IncomingIgniteDuration", "OfferingBuffEffect",
		"MinionArea", "WarcryPower", "ParryStunBuildup", "JaggedGroundMagnitude",
		"AllyDamage", "ArchonRecoveryRate", "ArchonEffect", "IncomingChillEffect",
		"FocusBonuses", "SmallPassiveEffect", "GloryCapacity", "ElementalApplication", "MovementSpeed",
		"AftershockArea", "UniqueBeastMovement", "TimeLostRadius", "CriticalNonDamaging", "MinionMovementSpeed",
		"MartialRequirements", "RageLoss", "ReadiedMovePenalty", "ComboChance", "StealthDetection",
		"IncomingChillDuration", "KnockbackDistance", "AllyAttackSpeed", "IntimidateEffect",
		"OfferingLife", "PuppetMasterEffect", "TotemCostEfficiency", "TotemSpeed", "AuraMagnitude",
		"CompanionMovementSpeed", "MetaEnergy", "PinDuration", "ElectrocuteBuildup", "RemnantEffect",
		"ManaRecovery", "WarcryCooldown", "OfferingDuration", "ThornsDamage", "GloryGeneration",
		"MovingSkillPenalty", "IncomingCritBonus", "TerrainArrowChance", "PinBuildup",
		"CurseEffectOnSelf", "ParryDuration", "ParryMagnitude", "BoltSpeed", "CurseArea", "SpellArea",
		"WarcryDuration", "AttributeRequirements", "ImpaleMagnitude", "AmbushImmobilisation",
		"ChillMagnitude", "ChillDuration", "FreezeDuration", "BlindEffect", "BlindDuration",
		"ParryDamage", "ParryArea", "DecayInflicted", "StunRecovery", "StunBuildup", "MeleeStunBuildup",
		"CharmCharges", "CharmEffect", "TotemPlacementSpeed", "TotemLife", "TotemDamage",
		"TotemAttackSpeed", "TotemCastSpeed", "MarkEffect", "CurseMagnitude", "WarcrySpeed",
		"BannerDuration", "SlamArea", "WarcryArea", "MinionReviveSpeed", "HeavyStunDecay",
		"ReceivedAilmentDuration", "ReceivedSlow", "BuffExpiry", "DebuffExpiry", "SlowMagnitude",
		"CompanionArea", "CompanionLife", "CompanionDamage", "PresenceArea", "SurroundedArea",
		"HinderDuration", "MinionLifeRecovery", "DarknessConsumed", "ThornsCritBonus", "CharmDuration",
		"RunicWard", "ArcaneSurgeEffect", "FlaskChargesOnKill", "ImmobilisationBuildup",
		"ProjectileStunBuildup", "AttackCostEfficiency", "IncomingIgniteMagnitude", "CullThreshold",
		"CurseDuration", "DazeMagnitude", "ArchonDuration", "JaggedGroundDuration", "FlaskCharges",
	} {
		if value := r.Modifiers.Resolve(key, nil); value.Known {
			s[key+"Pct"] = value.Apply(100, modifier.Exact) - 100
		}
	}
	derivedPassiveStats(r)
}

func derivedPassiveStats(r *calculation.Result) {
	s := r.Stats
	if v := r.Modifiers.Resolve("ElementalAilmentThreshold", nil); v.Known {
		s["ElementalAilmentThreshold"] = v.Apply(s["AilmentThreshold"], modifier.Floor)
	}
	for _, p := range []struct{ key, resource string }{{"ManaPerCharm", "Mana"}, {"LifePerEndurance", "Life"}, {"LifePerOffering", "Life"}} {
		if pct := r.Modifiers.Resolve(p.key+"Pct", nil).Base; pct > 0 {
			s[p.key] = math.Floor(s[p.resource] * pct / 100)
		}
	}
	if s["LifeOnKillPct"] > 0 {
		s["LifeOnKill"] = math.Floor(s["Life"] * s["LifeOnKillPct"] / 100)
	}
	if s["ManaGainKillPct"] > 0 {
		s["ManaOnKill"] = math.Floor(s["Mana"] * s["ManaGainKillPct"] / 100)
	}
	if s["AdditionalProjectiles"] > 0 && s["BoltProjectiles"] > 0 {
		s["BoltProjectiles"] += s["AdditionalProjectiles"]
	}
	passiveTimeFactors(s)
	if pct := s["LifePerMinionDeathPct"]; pct > 0 {
		s["LifePerMinionDeath"] = math.Floor(s["Life"] * pct / 100)
	}
	if s["FullLifeOnKillChance"] > 0 {
		s["FullLifeOnKillInterval"] = 100 / s["FullLifeOnKillChance"]
	}
	derivedHitStats(r)
}

func passiveTimeFactors(s map[string]float64) {
	for _, key := range []string{
		"MinionReviveSpeed", "HeavyStunDecay", "TotemPlacementSpeed", "StunRecovery", "BuffExpiry",
		"DebuffExpiry",
	} {
		if pct := s[key+"Pct"]; pct != 0 && pct > -100 {
			s[key+"TimeFactor"] = 100 / (100 + pct)
		}
	}
}

func derivedHitStats(r *calculation.Result) {
	s := r.Stats
	if s["MeleeStunBuildupPct"] != 0 || s["ProjectileStunBuildupPct"] != 0 || s["StunBuildupPct"] != 0 {
		s["MeleeStunFactor"] = 1 + (s["MeleeStunBuildupPct"]+s["StunBuildupPct"])/100
		s["ProjectileStunFactor"] = 1 + (s["ProjectileStunBuildupPct"]+s["StunBuildupPct"])/100
	}
	if s["SpellHinderChance"] > 0 {
		s["HitsPerHinder"] = 100 / s["SpellHinderChance"]
	}
	if s["MaimOnBleed"] > 0 {
		s["HitsPerMaimOnBleed"] = 100 / s["MaimOnBleed"]
	}
	explainPassiveStats(r)
}

func explainPassiveStats(r *calculation.Result) {
	recoupStats(r)
	s := r.Stats
	for _, key := range []string{
		"RageWhenHit", "IncomingIgniteMagnitudePct", "DazeMagnitudePct", "ArchonDurationPct", "JaggedGroundDurationPct",
		"ThornsDamagePct", "GloryGenerationPct", "CharmSlots", "KnockbackDistancePct", "OfferingLifePct",
		"PuppetMasterEffectPct", "AuraMagnitudePct", "TotemLimit", "PreserveInfusion",
		"AdditionalChainChance", "JadePerSecond", "SpellProjectilePairChance", "LifeOnRevive",
		"GloryPerKill", "ExtraFissureBranches", "SpellRepeatChance", "AttackRepeatChance",
		"ChillGroundChance", "ShockGroundChance", "TotemNeedsProjectile", "StrikeSplash", "ChillLimit",
		"PresenceSlow", "AttackMaim", "IntimidateSeconds", "SpellHinderChance", "MaimOnBleed",
		"ForkChance", "ParryDamagePct", "DecayInflictedPct", "TotemDamagePct", "TotemLifePct",
		"MinionReviveSpeedPct", "MeleeRage", "OpeningLife", "CompanionDamagePct",
		"MarkEffectPct", "CurseMagnitudePct", "LifePerMinionDeathPct",
	} {
		if s[key] != 0 {
			assumption(r, "tree.effects", "Отдельно показаны параметры условных действий дерева. Урон парирования, тотемов, спутников, события оглушения, ярости и возрождения не выводятся из одних процентных бонусов.")
			return
		}
	}
	if _, known := s["MeleeStunFactor"]; known {
		assumption(r, "tree.effects", fmt.Sprintf("Накопление тяжёлого оглушения от попаданий. Общий бонус %+.4g%%, с учётом ближнего боя %+.4g%%, для снарядов %+.4g%%. Время до первого оглушения оценивается при заданном пороге противника.", s["StunBuildupPct"], s["StunBuildupPct"]+s["MeleeStunBuildupPct"], s["StunBuildupPct"]+s["ProjectileStunBuildupPct"]))
	}
}

func recoupStats(r *calculation.Result) {
	s := r.Stats
	active := false
	for _, key := range []string{
		"LifeRecoup", "ManaRecoup", "EnergyShieldRecoup", "PhysicalLifeRecoup", "ElementalLifeRecoup",
		"ElementalEnergyShieldRecoup", "PhysicalEnergyShieldRecoup",
	} {
		if pct := r.Modifiers.Resolve(key, nil).Base; pct > 0 {
			s[key+"Pct"] = pct
			active = true
		}
	}
	shareLifeRecoup(r)
	speed := r.Modifiers.Resolve("RecoupSpeed", nil).Increased
	if active || speed > 0 {
		s["RecoupSeconds"] = rules.Number("recoup_duration", speed)
	}
}

func shareLifeRecoup(r *calculation.Result) {
	if r.Modifiers.Resolve("LifeRecoupAlsoEnergyShield", nil).Base <= 0 {
		return
	}
	s := r.Stats
	s["LifeRecoupAlsoEnergyShield"] = 1
	// Восполнение щита независимо от того, сколько здоровья недостаёт.
	for _, kind := range []string{"", "Physical", "Elemental"} {
		if life := s[kind+"LifeRecoupPct"]; life > 0 {
			key := kind + "EnergyShieldRecoup"
			s[key+"Pct"] = max(0, r.Modifiers.Resolve(key, nil).Base) + life
		}
	}
}

// После переноса и снижения урона каждая часть возвращается независимо.
// Урон щиту тоже входит в полученный удар. Переданная тени часть исключена.
func (p *defenceSeries) recoupHit(s map[string]float64, hit float64) {
	duration := s["RecoupSeconds"]
	if duration <= 0 && s["ShieldRecoupPerHit"]+s["DeflectedLifeRecoup"]+(s["LifeRecoupPerPhysicalHit"]+s["LifeRecoupPerFireHit"]) > 0 {
		duration = rules.Number("recoup_duration", 0)
	}
	if duration <= 0 || s["EstimatedHitTaken"] <= 0 {
		return
	}
	if v := s["DeflectedLifeRecoup"] + (s["LifeRecoupPerPhysicalHit"] + s["LifeRecoupPerFireHit"]); v > 0 {
		p.conditionalRecoup(s, duration, v, "Life")
	}
	if v := s["ShieldRecoupPerHit"]; v > 0 {
		p.recoup = append(p.recoup, recoupWindow{p.at + duration, v / duration, "EnergyShield"})
	}
	scale := hit / s["EstimatedHitTaken"]
	physical := s["EstimatedPhysicalHitTaken"] * scale
	elemental := (s["EstimatedFireHitTaken"] + s["EstimatedColdHitTaken"] + s["EstimatedLightningHitTaken"]) * scale
	for _, key := range []string{"Life", "Mana", "EnergyShield"} {
		amount := hit*s[key+"RecoupPct"] + physical*s["Physical"+key+"RecoupPct"] + elemental*s["Elemental"+key+"RecoupPct"]
		if amount > 0 {
			p.recoup = append(p.recoup, recoupWindow{p.at + duration, amount / (100 * duration), key})
		}
	}
}

// Временные эффекты создают собственные порции вне постоянных процентов.
func (p *defenceSeries) conditionalRecoup(s map[string]float64, duration, amount float64, pool string) {
	w := recoupWindow{p.at + duration, amount / duration, pool}
	p.recoup = append(p.recoup, w)
	if pool == "Life" && s["LifeRecoupAlsoEnergyShield"] > 0 {
		w.pool = "EnergyShield"
		p.recoup = append(p.recoup, w)
	}
}

func (p *defenceSeries) restoreWindow(s map[string]float64, w recoupWindow, elapsed float64) {
	current, maximum := &p.life, s["LifeUnreserved"]
	switch w.pool {
	case "Mana":
		current, maximum = &p.mana, s["ManaUnreserved"]
	case "EnergyShield":
		current, maximum = &p.shield, s["EnergyShield"]
		if _, ok := s["ShieldRecoupPerHit"]; ok {
			maximum = min(maximum, s["Armour"])
		}
	}
	actual := min(elapsed*w.rate, max(0, maximum-*current))
	*current += actual
	s[w.pool+"Recouped"] += actual
}
