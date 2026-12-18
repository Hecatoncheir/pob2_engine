"""Дары предметов и пассивов. Частота относится к источнику, до затрат и перезарядки."""

import xml.etree.ElementTree as ET

# Ни одно внешнее событие не включается в пользовательских сборках автоматически.
GIFT_PAIRS = {
    "AscendancyCommandSquireWarcry": ("mace", "Gems/SkillGemArmourBreaker"),
    "ScavengedPlating": ("mace", "Gems/SkillGemArmourBreaker"),
    "SanguineRevelry": ("mace", "Gems/SkillGemArmourBreaker"),
    "CloakOfDarkness": ("mace", "Gems/SkillGemArmourBreaker"),
    "Eclipse": ("mace", "Gems/SkillGemArmourBreaker"),
    "EngulfInDarknessFromHitWithChaosSkills": ("mace", "Gems/SkillGemEssenceDrain"),
    "ContingencyPlan": ("trap", "Gems/SkillGemFireTrap"),
    "EchoingStrikes": ("mace", "Gems/SkillGemArmourBreaker"),
    "Refutation": ("mace", "Gems/SkillGemArmourBreaker"),
    "TriskelionCascade": (None, "Gems/SkillGemIceNova"),
    "MantraOfDestruction": ("staff", "Gems/SkillGemIceStrike"),
    "EmergencyReload": ("crossbow", "Gem/SkillGemRapidShot"),
    "ShardScavenger": ("crossbow", "Gem/SkillGemFragmentationRounds"),
}

SPELL_PAIRS = {"AscendancySummonFireDjinn", "GrimBargain", "PinnacleOfPower", "ManaTempest", "EternalManaTempest", "StaffUnleash", "AscendancyUnleash",
               "AscendancyUnboundAvatar", "Trinity", "AscendancyPyromanticPact", "DancingMirages",
               "AscendancyTemporalRift", "RemnantsOfKalguur","AscendancyRemnantsOfKalguur","SoulOffering", "Leylines", "PowerLeylines", "AscendancyLeylines",
               "AscendancySorceryWard", "SirensScales", "BloodSacrifice","AscendancyDemonForm"}

GUARDS = {
    "Parry": "parryshield",
    "ParrySword": "dual_sword",
    "ParryDagger": "dual_dagger",
    "ParrySwordTwoHand": "two_hand_sword",
    "Redirection": "staff",
    "ShieldBlock": "shield",
}

EVENTS = {
    "AscendancyCommandSquireWarcry": {"warcryPower": 12},
    "AscendancySummonWaterDjinn": {"minionSpecial": True, "physicalHit": 100, "incomingInterval": 1},
    "AscendancyCommandWaterDjinnOasis": {"enemyOnChilledGround": True, "physicalHit": 45, "incomingInterval": 1},
    "AscendancyCommandWaterDjinnGroundBurst": {"enemyOnChilledGround": True, "freezeThreshold": 100},
    "AscendancyCommandWaterDjinnESRecharge": {"physicalHit": 45, "incomingInterval": 2},
    "AscendancyCommandSandExplodeTeleport": {"djinnTeleports": 3},
    "AscendancyCommandSandDaggerSlam": {"djinnSlamStages": 4, "enemyHeavyStunThreshold": 300},
    "AscendancyCommandFireDjinnMassFusillade": {"djinnProjectileHits": 10, "enemyImmobilised": True},
    "AscendancyCommandFireDjinnFlameRunes": {"djinnProjectileHits": 2},
    "AscendancyCommandSquireShieldWall": {"wallBreakDelay": 0.3, "wallSlam": True},
    "ScavengedPlating": {"hitChance": 100, "enemyArmour": 30, "enemyRare": True, "physicalHit": 80, "incomingInterval": 1, "incomingMelee": True},
    "SanguineRevelry": {"hitChance": 100, "enemyBleeding": True, "physicalHit": 100, "incomingInterval": 1},
    "NullTrap": {"trapKillsPerSecond": 1, "engulfedKills": True, "hitChance": 100},
    "GrimBargain": {"critChance": 100},
    "CloakOfDarkness": {"inStealth": True, "initialDarkness": 30, "incomingInterval": 1, "physicalHit": 100},
    "Eclipse": {"initialDarkness": 30, "initialGlory": 100},
    "EngulfInDarknessFromHitWithChaosSkills": {"trapKillsPerSecond": 1, "engulfedKills": True, "hitChance": 100},
    "Refutation": {"physicalHit": 50, "incomingInterval": 1},
    "TriskelionCascade": {"triskelionOverlaps": 1},
    "MantraOfDestruction": {"baseCombo": 8, "mantraKills": 1, "hitChance": 100},
    "EchoingStrikes": {"frenzyCharges": 3, "echoOverlaps": 1, "hitChance": 100},
    "LiguriumSelfSacrificePlayer": {"initialShield": 0, "hitRecently": True},
    "PinnacleOfPower": {"powerCharges": 3},
    "ShardScavenger": {"enemyFrozen": True},
    "WindSerpentsFury": {"frenzyCharges": 3},
    "StormLance": {"frenzyCharges": 3},
    "GlacialLance": {"frenzyCharges": 1, "lanceShrapnelHits": 3},
    "ShockchainArrow": {"enemyShocked": True, "shockChance": 0, "nearbyEnemies": 3, "shockWaveOverlaps": 1},
    "MoltenForge": {"strikeAnvil": True, "anvilIgnited": True},
    "MoltenBlast": {"enemyArmour": 100, "hitChance": 100, "igniteChance": 100},
    "RainOfSteel": {"initialGlory": 40, "bladeBeamContact": True},
    "WeaponmasterTriggeredBladePillar": {"slamEventRate": 3, "bladeBeamContact": True},
    "TriggeredBuriedBladeFromFrenzyCharge": {"spentFrenzyHitRate": 1},
    "AscendancyManifestWeapon": {"baseCompanionLife": 500, "recentAttackCriticals": 7},
    "EternalMarch": {"initialDeadMinions": 1, "minionLifeBase": 350},
    "TameBeast": {"rareBeast": True, "beastKillSeconds": 3},
    "TamedCompanion": {"tamedBeast": True, "beastAttackSeconds": 1, "baseCompanionLife": 100,
                        "minionBaseHit": 100, "physicalHit": 100, "incomingInterval": 1},
    "EternalManaTempest": {"manaFlaskUsed": True},
    "AscendancyUnboundAvatar": {"initialUnboundFury": 100},
    "AscendancyTemporalRift": {"physicalHit": 50, "incomingInterval": 1},
    "AscendancyEncasedInJade": {"physicalHit": 50, "incomingInterval": 1, "initialJade": 10},
    "AscendancyTimeFreeze": {"physicalHit": 50, "incomingInterval": 1, "singleAttacker": True},
    "VoltaicMark": {"electrocutionThreshold": 100},
    "HammerOfTheGods": {"initialGlory": 20},
    "SpearOfSolaris": {"initialGlory": 20},
    "Sandblast": {"initialGlory": 100},
    "RighteousDescent": {"divineFragments": 1},
    **{key: {"physicalHit": 20, "incomingInterval": 1, "enemyDistance": .5} for key in GUARDS},
    "RemnantsOfKalguur": {"trapKillsPerSecond": 2},
    "AscendancyRemnantsOfKalguur": {"trapKillsPerSecond": 2},
    "FeastOfFlesh": {"nearbyCorpses": 6, "initialLife": 500, "initialMana": 200},
    "BloodRage": {"currentRage": 25},
    "Leylines": {"leylineContactSeconds": 10},
    "AscendancyLeylines": {"leylineContactSeconds": 10},
    "PowerLeylines": {"leylineContactSeconds": 10},
    "AscendancySorceryWard": {"fireHit": 50, "incomingInterval": 1},
    "SirensScales": {"physicalHit": 80, "coldHit": 70, "incomingInterval": 1},
    "SoulExtraction": {"initialDecay": 500},
    "SoulOffering": {"offeringSkeletons": 2},
    "PainOffering": {"offeringSkeletons": 1},
    "ProfaneRitual": {"nearbyCorpses": 5},
    "TriggeredSandDiskBloodGround": {"expiredDiskRate": .2},
    "AnchorDrop": {"heavyStunEventRate": 1, "enemyUnique": True},
    "AscendancyVividStampede": {"stagHitRate": 1},
    "ExplodingPoisonToad": {"poisonToadRate": 2},
    "IceFragments": {"fragmentLaunchRate": 1},
    "ByrnabasTornadoCold": {"twisterContact": 2},
    "ByrnabasTornadoLightning": {"twisterContact": 2},
    "MoltenShower": {"moltenShowerRate": 1},
    "SmashToSmithereens": {"heavyStunEventRate": 1},
    "MountainsWake": {"mountainsWakeRate": 1},
    "TriggeredThunderousImpact": {"thunderImpactRate": 1},
    "ChayulaCloneBodySwap": {"keeperSacrificeRate": .25},
    "EternalScreams": {"pinEventRate": .5, "pinEventDuration": 1.5},
    "AscendancySandOfTheSlums": {"heavyStunEventRate": .5},
    "TriggeredFleshChunksOnKill": {"fragmentKillRate": 1},
    "TriggeredImpalingBladeOnStun": {"heavyStunEventRate": 1},
    "TriggeredIceFragmentsOnHit": {"hitFrozenRate": 1},
    "TriggeredElementalDischargeOnConsumeIgnite": {"consumedIgniteRate": 2},
    "TriggeredBoneShrapnelOnPin": {"pinEventRate": .5},
    "TriggeredAcceleratedGrowthOnDrench": {"drenchEventRate": .5},
    "TriggeredMoonbeamFromPowerCharge": {"powerHitRate": 1, "powerCharges": 2},
    "TriggeredCraterFromEnduranceCharge": {"enduranceSlamRate": 1, "enduranceCharges": 2},
}

ARMED = {
    "AnchorDrop", "AscendancyVividStampede", "IceFragments", "MoltenShower",
    "SmashToSmithereens", "AscendancySandOfTheSlums", "TriggeredFleshChunksOnKill",
    "TriggeredImpalingBladeOnStun", "TriggeredIceFragmentsOnHit",
    "TriggeredMoonbeamFromPowerCharge", "TriggeredCraterFromEnduranceCharge",
}


def prepare(doc, key):
    params = EVENTS.get(key)
    if not params:
        return
    config = doc.find(".//ConfigSet")
    for field, value in params.items():
        attr = "boolean" if isinstance(value, bool) else "number"
        ET.SubElement(config, "Input", name=field, **{attr: str(value).lower()})
