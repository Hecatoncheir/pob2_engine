"""Парная проверка условий дерева 1.0.0 на копиях XML через MCP."""

import argparse
import concurrent.futures
import csv
import hashlib
import json
import math
import xml.etree.ElementTree as ET
from pathlib import Path

from audit import Client
from check_coverage import call

ROOT = Path(__file__).resolve().parents[2]
CASES = ROOT / "testdata/native/rotation_cases.json"
# Дополнительное действие задаёт источник события. Его урон не подменяет
# урон основной группы. В обеих копиях совпадают камни, предметы и условия.
PROFILES = {
    "Perforate": "RavenousSeconds LifeFlaskRage RageOnTotem HumanRageHeal ShareLeech AggravateOnInflict BloodExplosion BleedBloodGround BloodFever SwordStrikeRange SandDiskTravel BloodFever ComboOnAttack CrossSetCombo TheopolisSeconds SarnSeconds SatiatedInterval RageOnKill LifeOnKillPct",
    "Earthshatter": "AlternateSlam AncestralWindow AreaKnockbackChance BoostedOnslaught CritStunBuildup ExtraEmpower EmpoweredExplosion FissureBranchChance FissureChance FissureLimit JaggedRadius IntimidateChance IntimidateEffect LifeOnHeavyStun EnduranceOnStun StunCull OvergrownTotem WarcryFissure PeriodicFissure CryDebilitate WarcryCleanseIgnite",
    "IceShot": "ArrowPierce BowExtraProjectileChance ExtraProjectileChance ForkAdditionalChance MovingPair PierceBroken ProjectilePin SoaringGroundSeconds MarkBlind MarkWeakness EnemyCannotCrit PinDisable",
    "IceStrike": "StaffKnockback TrainingChaos PowerOnInfusion ImmobilisationBuildup",
    "LightningArrow": "LightningChainChance GroundElectrocute ReapplyShock",
    "Fireball": "BurningExplosion IgniteSpread ReflectIgnite SurgeOnCrit ManaArchon",
    "BoneCage": "PhysicalCritPin",
    "ShadowAssault": "BuriedBladeLimit",
    "FrostWall": "IceCrystalLife",
    "SkeletalBrute": "MinionCooldown",
    "SkeletalSniper": "CommandArchonChance",
    "RaiseZombie": "TemporaryMinionLimit MinionWither MinionRecoup MinionPhysicalReduction MinionLifeRegenPct MinionLifeAsShield MinionEvasion MinionColdResist MinionFireResist MinionLightningResist MinionLightningResistMax MinionColdResistMax MinionFireResistMax MinionCooldown",
    "EssenceDrain": "EntryWither EnemyLifeRegeneration StopEnemyRecharge CurseDelay ExtraCurse PermanentPinnedCurse CursePerImpale CurseEffect NoEnemyRegen",
    "Bonestorm": "ChannelCleanse StunAvoidance",
    "PlayerDefault1HAxe": "AxeOnslaught",
    "OrbOfStorms": "OrbLimit",
}
AUX = {
    "AscendancyVividStampede": "StagDamage StagLeap StagShock EndWisp",
    "ArtilleryBallista": "BallistaLimit BallistaImmobilisation",
    "ShockwaveTotem": "RageOnTotem TotemPlacementRange TotemOnslaughtDelay TotemSpeedFloor TotemStunPerRage TotemInvulnerable Embankment EnemyLeechImmune ReceivedSlow RavenousSeconds",
    "AncestralWarriorTotem": "OvergrownTotem MeleeTotemLimit TotemExplosion",
    "Enfeeble": "EnemyLifeRegeneration StopEnemyRecharge CurseDelay ExtraCurse PermanentPinnedCurse CursePerImpale CurseEffect",
    "VolcanicFissure": "PeriodicFissure WarcryFissure",
    "Intimidate": "CryDebilitate WarcryCleanseIgnite ExtraEmpower",
    "WarBanner": "AllyGloryGeneration GloryOnBoost GloryPerRare GloryPerTick RetainGloryChance LifeOnBanner ManaOnBanner BannerRefund BannerLingerSeconds SelfAura BannerAuraMagnitude BannerCleanse",
    "BoneOffering": "OfferingCull OfferingPerPower OfferingLife SelfOffering",
    "RhoaMount": "MinionReviveSpeed CompanionInheritStrength CompanionWeaponDamage CompanionOnslaughtOnKill CompanionPoisonChance CompanionFlask ShareLeech ShareLifeFlask Cull",
    "IceFragments": "FragmentProjectiles IceFragmentDoubleChance",
    "SeethingMetal": "DoubleDaggerProjectileChance",
    "FreezingTrap": "HazardImmobilisation HazardSlowMagnitude",
    "SnipersMark": "MarkBlind MarkWeakness EnemyCannotCrit",
    "ChayulaClone": "TrainingChaos",
    "Entangle": "FlaskOvergrow",
    "AscendancySummonInfernalHound": "InfernalHoundLimit",
}
WEAPONS = {
    "Perforate": "Vampiric Longsword",
    "Earthshatter": "Wooden Club",
    "IceStrike": "Wrapped Quarterstaff",
    "LightningArrow": "Shortbow",
    "IceShot": "Shortbow",
    "PlayerDefault1HAxe": "Dull Hatchet",
    "Frostbolt": "Skinning Knife",
    "ShadowAssault": "Skinning Knife",
}
VALUES = {
    "ascendancyTrials": 4,
    "campaignSpirit": 100,
    "enemyLevel": 70,
    "rotationSeconds": 10,
    # Для проверки длительных эффектов герой должен пережить десять попаданий.
    "physicalHit": 20,
    "fireHit": 10,
    "enemyMaxLife": 6000,
    "enemyRegen": 5,
    "incomingInterval": 1,
    "initialMana": 80,
    "initialLife": 430,
    "enemyArmour": 1200,
    "currentRage": 10,
    "companionLife": 700,
    "nearMinions": 2,
    "nearTotems": 2,
    "nearRareCount": 1,
    "killLife": 800,
    "baseKills": 4,
    "powerCharges": 1,
    "enduranceCharges": 1,
    "physicalHitsTaken": 4,
    "enemyImpales": 5,
    "baseBloodDot": 15,
    "baseBloodSeconds": 5,
    "baseCurseDelay": 2,
    "baseCurseDuration": 4,
    "baseCurseMagnitude": 20,
    "baseDazeSeconds": 3,
    "baseImmobilisation": 50,
    "baseBannerDuration": 4,
    "baseBannerMagnitude": 20,
    "baseBannerCost": 25,
    "baseGlory": 10,
    "spentGlory": 25,
    "basePuppetDuration": 4,
    "basePuppetLimit": 4,
    "baseChains": 1,
    "baseBranches": 1,
    "baseLimit": 1,
    "baseIceLife": 200,
    "baseBladeLimit": 3,
    "baseOfferingEffect": 20,
    "baseOfferingLife": 250,
    "baseDefiler": 3,
    "baseCorpseCount": 6,
    "baseChannelSeconds": 5,
    "selfCurses": 3,
    "baseInfusions": 4,
    "baseInfusionLimit": 3,
    "coldRemnants": 3,
    "lightningRemnants": 1,
    "fireRemnants": 2,
    "baseDarkness": 20,
    "baseThorns": 50,
    "incomingBreak": 60,
    "incomingBleed": 25,
    "incomingHits": 5,
    "incomingDuration": 4,
    "receivedSlow": 30,
    "baseWard": 150,
    "blockPenalty": 30,
    "stunGain": 100,
    "stunElapsed": 1,
    "stunDecay": 10,
    "baseParryRange": 2,
    "baseMeleeRange": 2,
    "blockStun": 2,
    "knockbackMetres": 2,
    "sprintBonus": 40,
    "baseShockEffect": 20,
    "baseShocks": 4,
    "baseTempestDurability": 100,
    "existingWisps": 1,
    "baseStanceTime": 1,
    "remnantsNearby": 4,
    "nearIgniteSeconds": 3,
    "spreadDistance": 1,
    "plantsNearby": 3,
    "basePowerKills": 250,
    "warcryUses": 2,
    "warcryCount": 1,
    "warcryEnemies": 3,
    "pierceCount": 1,
    "minionLifeBase": 500,
    "minionEvasionBase": 250,
    "minionHitSize": 180,
    "minionBaseResist": 30,
    "minionReviveSeconds": 5,
    "minionCooldownSeconds": 5,
    "minionSpecialDamage": 200,
    "minionHitsRate": 3,
    "companionStrength": 20,
    "companionKills": 3,
    "baseCompanionDamage": 80,
    "baseCommands": 3,
    "baseTotemLimit": 1,
    "initialTotemLife": 120,
    "totemAge": 1,
    "summonedTotems": 2,
    "baseTotemRange": 4,
    "baseTotemSpeed": 60,
    "boostedUses": 3,
    "baseBoostHits": 4,
    "conduitUses": 2,
    "brinerotArcs": 3,
    "strikesInConduit": 4,
    "eruptionHits": 5,
    "tempestBreaks": 2,
    "basePhylacteryBonus": 30,
    "baseCombo": 4,
    "comboOther": 3,
    "stagAngle": 1,
    "stagLeaps": 2,
    "hazardSlow": 30,
    "groundRadius": 1,
    "enemyPower": 5,
    "enemyCritBonus": 50,
    "fuseSeconds": 2,
    "sandDistance": 5,
    "culledPower": 10,
    "baseSpentMana": 1600,
    "iceCrystalDelay": 1,
    "baseProjectileCount": 1,
    "baseCritHits": 2,
}
FLAGS = {
    "enemyRare enemyInPresence": "*",
    "enemyMarked markedNearby markedConsumed": "EnemyCannotCrit MarkBlind MarkWeakness",
    "isBlocked": "BlockRecovery BlockingMovePenalty BlockedKnockbackDistance",
    "lifeFlaskUsed lowCompanion": "LifeCleanseBleed LifeCleanseCorruptedBlood LifeFlaskRage ShareLifeFlask CompanionFlask",
    "manaFlaskUsed": "ManaCleanseIgnite ManaCleanseShock ManaCleanseCurse ManaCleanseChill ManaFlaskLife",
    "rareStun triggeredStun enemyHeavyStunned": "AncestralWindow EnduranceOnStun LifeOnHeavyStun StunCull",
    "enemyBleeding jaggedGround": "AggravateOnInflict RageOnKill BloodExplosion",
    "archon": "ShockImmune ChillImmune FreezeImmune",
    "boostedSkill": "GloryOnBoost IntimidateChance IntimidateEffect BoostedOnslaught",
    "usingBanner nearBanner": "AllyGloryGeneration SelfAura BannerCleanse BannerRefund BannerLingerSeconds BannerAuraMagnitude LifeOnBanner ManaOnBanner",
    "hasTotem meleeTotem": "MeleeTotemLimit TotemExplosion TotemInvulnerable RavenousSeconds OvergrownTotem TotemStunPerRage",
    "bearNearby": "CompanionIntercept",
    "overgrown": "OvergrownTotem",
    "humanRecently": "HumanRageHeal",
    "enemyPinned": "PermanentPinnedCurse PinDisable",
    "infusionUsed": "PowerOnInfusion",
    "incomingFreeze": "FreezeImmune IncomingFreezeDuration",
    "incomingElectrocute": "ElectrocuteImmune",
    "incomingLightStun": "LightStunImmune StunAvoidance SprintDiscipline",
    "incomingIgnite": "IgniteImmune ManaCleanseIgnite WarcryCleanseIgnite IncomingIgniteDuration BannerCleanse",
    "incomingBleeding": "BleedImmune DeflectedBleedImmune LifeCleanseBleed",
    "incomingPoison": "PoisonImmune SingleDamagingAilment",
    "deflectedHit": " DeflectedBleedImmune DeflectedMaimImmune DeflectRecoupLife",
    "ownBloodGround killBlood": "BloodFever BloodExplosion",
    "hasDamagingAilment": "SingleDamagingAilment",
    "justEntered": "EntryWither",
    "killByTotem": "TotemExplosion",
    "usingOwl": "SoaringGroundSeconds",
    "openingBlow": "Decimating",
    "stealthBrokenRecently": "CollectOnBreak",
    "sprinting": "SprintDiscipline",
    "stunned": "StunRegen",
    "enemyBlinded": "ReflectBlind",
    "newDot": "DotTransition",
    "onSandStance": "SarnSeconds SandDiskTravel",
    "onBloodStance": "TheopolisSeconds",
    "perforateReadied": "TheopolisSeconds SarnSeconds SandDiskTravel",
    "shieldRechargeStarted": "RechargeArchon",
    "honourbound": "ShrineSeconds",
    "flagCharmed": "ManaCharmCost CharmRepeat",
    "flaskUsed": "FlaskOvergrow",
    "usingBasicJewel": "Phylactery PhylacteryEffect",
    "usingWisp": "EndWisp",
    "enemyBurning": "BurningExplosion IgniteSpread",
    "warcryActive": "CryDebilitate",
}


def profiles(keys, catalog, warband):
    main = next(
        (name for name, stats in PROFILES.items() if keys.intersection(stats.split())),
        "Frostbolt",
    )
    side = [name for name, stats in AUX.items() if keys.intersection(stats.split())]
    gems = [catalog[name] for name in [main, *side]]
    if warband:
        gems.append(warband)
    return main, gems


# Включаем только события данной проверки. Числа задают начальные
# условия и внешние события, наблюдаемые действия берём из ротации.
INPUTS = {
    "baseKills killLife": "BloodExplosion BurningExplosion EmpoweredExplosion TotemExplosion AxeOnslaught BoostedOnslaught RageOnKill LifeOnKillPct",
    "incomingBreak": "ArmourBreakTaken",
    "blockStun blockPenalty knockbackMetres": "BlockRecovery BlockingMovePenalty BlockedKnockbackDistance",
    "baseWard": "UniversalWard",
    "enemyRegen": "NoEnemyRegen EnemyLifeRegeneration",
    "baseThorns": "BodyArmourThorns ThornsLifeLeech ThornsIgnoreArmourChance",
    "baseBloodDot baseBloodSeconds": "SatiatedInterval BleedBloodGround BloodFever",
    "baseGlory spentGlory baseBannerCost baseBannerDuration baseBannerMagnitude": "AllyGloryGeneration GloryOnBoost GloryPerRare GloryPerTick RetainGloryChance LifeOnBanner ManaOnBanner BannerRefund BannerLingerSeconds SelfAura BannerAuraMagnitude BannerCleanse",
    "baseCurseDelay baseCurseDuration baseCurseMagnitude enemyImpales": "CurseDelay CurseEffect CursePerImpale ExtraCurse PermanentPinnedCurse",
    "baseChannelSeconds selfCurses": "ChannelCleanse",
    "baseDazeSeconds": "DazeDuration",
    "baseImmobilisation": "BallistaImmobilisation HazardImmobilisation ImmobilisationBuildup",
    "basePuppetDuration basePuppetLimit": "PuppetMasterDuration PuppetMasterLimit",
    "baseChains": "LightningChainChance ConduitStrike TwinConduit BrinerotChain",
    "baseBranches": "FissureChance FissureBranchChance OvergrownTotem",
    "baseLimit": "FissureLimit OrbLimit TemporaryMinionLimit InfernalHoundLimit ExtraCurse",
    "baseIceLife iceCrystalDelay": "IceCrystalLife",
    "baseBladeLimit": "BuriedBladeLimit",
    "baseOfferingEffect baseOfferingLife culledPower": "OfferingCull OfferingPerPower OfferingLife SelfOffering",
    "baseDefiler baseCorpseCount physicalHitsTaken": "CorpseDefiler LoseDefiler",
    "baseInfusions baseInfusionLimit coldRemnants lightningRemnants fireRemnants": "InfusionLimit RotateInfusion AdditionalInfusionChance",
    "baseDarkness": "DarknessRegen",
    "incomingBleed": "CorruptedBloodLoss",
    "receivedSlow": "ReceivedSlow",
    "stunDecay baseParryRange": "ParryPoiseDecay ParryRange",
    "baseMeleeRange": "SwordStrikeRange",
    "sprintBonus": "SprintDiscipline",
    "baseShocks": "ReapplyShock",
    "baseShockEffect": "StagShock",
    "baseTempestDurability tempestBreaks": "TempestSlam TripleTempest",
    "existingWisps": "EndWisp",
    "baseStanceTime": "SarnSeconds TheopolisSeconds",
    "remnantsNearby": "CollectOnBreak DarkguardPerRemnant",
    "nearIgniteSeconds spreadDistance": "IgniteSpread",
    "plantsNearby": "FlaskOvergrow",
    "basePowerKills": "PowerKillstreak",
    "warcryUses warcryCount warcryEnemies": "WarcryCleanseIgnite WarcryFissure ExtraEmpower CryDebilitate",
    "pierceCount": "ArrowPierce",
    "minionLifeBase minionEvasionBase minionHitSize minionBaseResist minionReviveSeconds minionCooldownSeconds": "MinionPhysicalReduction MinionRecoup MinionColdResist MinionFireResist MinionLightningResist MinionColdResistMax MinionLightningResistMax MinionFireResistMax MinionCooldown MinionReviveSpeed MinionLifeRegenPct MinionLifeAsShield MinionEvasion",
    "minionSpecialDamage stagAngle stagLeaps": "StagShock StagDamage StagLeap",
    "companionStrength companionKills baseCompanionDamage": "CompanionInheritStrength CompanionOnslaughtOnKill CompanionWeaponDamage CompanionPoisonChance CompanionFlask ShareLeech ShareLifeFlask",
    "baseCommands": "CommandArchonChance",
    "initialTotemLife baseTotemLimit totemAge summonedTotems baseTotemRange baseTotemSpeed": "TotemInvulnerable TotemSpeedFloor TotemOnslaughtDelay TotemStunPerRage TotemPlacementRange MeleeTotemLimit BallistaLimit RageOnTotem",
    "baseBoostHits boostedUses": "IntimidateChance IntimidateEffect GloryOnBoost",
    "conduitUses brinerotArcs strikesInConduit": "TwinConduit ConduitStrike BrinerotChain",
    "eruptionHits": "EruptionForged",
    "basePhylacteryBonus": "Phylactery PhylacteryEffect",
    "baseCombo comboOther": "ComboOnAttack CrossSetCombo",
    "hazardSlow": "HazardSlowMagnitude",
    "groundRadius": "GroundArea",
    "sandDistance": "SandDiskTravel",
    "fuseSeconds": "IceFragmentDoubleChance FragmentProjectiles",
    "baseSpentMana": "ManaArchon",
    "baseProjectileCount": "ArrowPierce ExtraProjectileChance BowExtraProjectileChance MovingPair DoubleDaggerProjectileChance FragmentProjectiles",
}
BASE_FIELDS = set(VALUES).difference(" ".join(INPUTS).split(), {"baseCritHits"})


def conditions(keys, flags):
    fields = BASE_FIELDS.copy()
    for inputs, names in INPUTS.items():
        if keys.intersection(names.split()):
            fields.update(inputs.split())
    config = {k: VALUES[k] for k in fields}
    if "ForkAdditionalChance" in keys:
        config["forkingProjectile"] = True
    if "TotemInvulnerable" in keys:
        config["minionHitSize"] = 180
    if "MinionCooldown" in keys:
        config.update(minionSpecial=True, rotationSeconds=12, minionCooldownSeconds=4)
    if "CommandArchonChance" in keys:
        config.pop("baseCommands", None)
        config.update(minionSpecial=True, initialMana=380)
    if "ManaArchon" in keys:
        config.pop("baseSpentMana", None)
        config.update(manaSpentTowardArchon=390, initialMana=380)
    if "RavenousSeconds" in keys:
        config.update(lifeLeechPct=5, hasTotem=True)
    if "MinionWither" in keys:
        config.pop("minionHitsRate", None)
    if keys.intersection(
        ["BodyArmourThorns", "ThornsLifeLeech", "ThornsIgnoreArmourChance"]
    ):
        config["incomingMelee"] = True
    if "OrbLimit" in keys:
        config["initialMana"] = 420
    if "UniversalWard" in keys:
        config["fireHit"] = 0
    if "TemporaryMinionLimit" in keys:
        config.update(minionCount=9, initialMana=480, baseLimit=7)
    for element in ("Cold", "Lightning", "Fire"):
        if any(k.startswith("Minion" + element) for k in keys):
            config["minionTakes" + element] = True
            config["minionHitSize"] = (
                240 if not any(k.endswith("ResistMax") for k in keys) else 300
            )
    if keys.intersection(
        [
            "MinionPhysicalReduction",
            "MinionLifeRegenPct",
            "MinionLifeAsShield",
            "MinionRecoup",
        ]
    ):
        config.update(minionTakesPhysical=True, minionHitSize=175)
    if "ShareLeech" in keys:
        config["lifeLeechPct"] = 5
    if "ArmourRecoup" in keys:
        config["initialShield"] = 0
    if "OfferingCull" in keys:
        config["enemyCurrentLife"] = 200
    if "EnemyLeechImmune" in keys:
        config["enemyLifeLeech"] = 150
    if "EnemyCannotCrit" in keys:
        config["enemyCritChance"] = 12
    if "StopEnemyRecharge" in keys:
        config["enemyRecharge"] = 8
    if "PinDisable" in keys:
        config.update(pinSeconds=3, enemyActionsPerSecond=2)
    if "DotTransition" in keys:
        config["incomingDot"] = 20
    if any(x.endswith("Explosion") for x in keys) or keys.intersection(
        [
            "IgniteSpread",
            "ForkAdditionalChance",
            "ArrowPierce",
            "BowExtraProjectileChance",
            "ExtraProjectileChance",
            "LightningChainChance",
            "PierceBroken",
            "MovingPair",
            "DoubleDaggerProjectileChance",
        ]
    ):
        config["nearbyEnemies"] = 4
    for inputs, names in FLAGS.items():
        if names == "*" or keys.intersection(names.split()):
            config.update(dict.fromkeys(inputs.split(), True))
    if any(config.get("incoming" + a) for a in ["Ignite", "Bleeding", "Poison"]):
        config["incomingDot"] = 20
    for k, v in flags.items():
        if not k.endswith("Skill") and k not in (
            "helmetArmourHigher",
            "helmetEvasionHigher",
            "rareOrUnique",
            "axe",
            "quarterstaff",
        ):
            config[k] = v
    if any(k.endswith("ResistMax") for k in keys):
        config["minionBaseResist"] = 85
    return config


def gear(main, flags, keys):
    items = {}
    if main in WEAPONS:
        items["Weapon 1"] = WEAPONS[main]
    if "CompanionWeaponDamage" in keys:
        items["Weapon 1"] = "Wooden Club"
    if "PoisonImmune" in keys and not flags.get("helmetArmourHigher"):
        items["Helmet"] = "Shabby Hood"
    if flags.get("helmetArmourHigher"):
        items["Helmet"] = "Rusted Greathelm"
    if keys.intersection({"ArmourRecoup", "UniversalWard", "BodyArmourThorns"}):
        items["Body Armour"] = (
            "Rarity: RARE\nTest\nGolden Mantle\n--------\n+200 to maximum Energy Shield\n+300 to Armour"
        )
    if keys.intersection(
        ["ShareLifeFlask", "CompanionFlask", "LifeFlaskRage", "LifeCleanseBleed"]
    ):
        items["Flask 1"] = (
            "Item Class: Life Flasks\nRarity: NORMAL\nUltimate Life Flask\n--------\nRecovers 300 Life over 3 Seconds\nConsumes 10 of 75 Charges on use"
        )
    return items


def make_xml(case, catalog, active, more, variant_name):
    pos, _, _, cid, name, asc, branch, ids, attrs, warband, flags, features = case
    keys = set(" ".join(features).split())
    main, gems = profiles(keys, catalog, warband)
    if variant_name in ("red", "green"):
        main, gems = "Perforate", [catalog["Perforate"]]
    if variant_name == "evasion":
        flags = dict(flags, helmetArmourHigher=False)
    cut = str(46070 if pos == 28254 else pos)
    keep = lambda line: ",".join(i for i in line.split(",") if active or i != cut)
    doc = ET.Element("PathOfBuilding2")
    ET.SubElement(
        doc,
        "Build",
        className=name,
        ascendClassName=branch or "None",
        level="90",
        mainSocketGroup="1",
    )
    tree = ET.SubElement(
        ET.SubElement(doc, "Tree", activeSpec="1"),
        "Spec",
        classId=str(cid),
        classInternalId=str(cid),
        ascendClassId=str(asc),
        nodes=keep(ids),
        treeVersion="1.0.0",
    )
    if keep(attrs):
        ET.SubElement(
            ET.SubElement(tree, "Overrides"), "AttributeOverride", intNodes=keep(attrs)
        )
    skills = ET.SubElement(
        ET.SubElement(doc, "Skills", activeSkillSet="1"), "SkillSet", id="1"
    )
    for i, gem in enumerate(gems):
        group = ET.SubElement(
            skills,
            "Skill",
            enabled="true",
            includeInFullDPS="false" if i else "true",
            mainActiveSkill="1",
        )
        ET.SubElement(
            group,
            "Gem",
            gemId=gem,
            skillId=gem,
            variantId=gem,
            enabled="true",
            level="10",
            quality="0",
            statSetIndex="1",
        )
    if "MinionWither" in keys:
        group = ET.SubElement(
            skills,
            "Skill",
            enabled="true",
            includeInFullDPS="true",
            mainActiveSkill="1",
        )
        gem = catalog["EssenceDrain"]
        ET.SubElement(
            group,
            "Gem",
            gemId=gem,
            skillId=gem,
            variantId=gem,
            enabled="true",
            level="10",
            quality="0",
        )
    if main == "OrbOfStorms":
        for ident, level in (("SupportGemUnleash", 1), ("SkillGemArc", 10)):
            gem = "Metadata/Items/Gems/" + ident
            group = skills[0]
            if ident.startswith("SkillGem"):
                group = ET.SubElement(
                    skills,
                    "Skill",
                    enabled="true",
                    includeInFullDPS="true",
                    mainActiveSkill="1",
                )
            ET.SubElement(
                group,
                "Gem",
                gemId=gem,
                skillId=gem,
                variantId=gem,
                enabled="true",
                level=str(level),
                quality="0",
            )
    if pos == 5332:
        support = {"red": "Brutality", "green": "MartialTempo", "blue": "ArcaneTempo"}[
            variant_name
        ]
        gem = "Metadata/Items/Gems/SupportGem" + support
        ET.SubElement(
            skills[0],
            "Gem",
            gemId=gem,
            skillId=gem,
            variantId=gem,
            enabled="true",
            level="1",
            quality="0",
        )
    items = ET.SubElement(doc, "Items", activeItemSet="1")
    slots = ET.SubElement(items, "ItemSet", id="1")
    for i, (slot, raw) in enumerate(gear(main, flags, keys).items(), 1):
        ET.SubElement(items, "Item", id=str(i)).text = raw
        ET.SubElement(slots, "Slot", name=slot, itemId=str(i))
    cfg = ET.SubElement(
        ET.SubElement(doc, "Config", activeConfigSet="1"), "ConfigSet", id="1"
    )
    for k, v in sorted((conditions(keys, flags) | more).items()):
        args = (
            {"boolean": str(v).lower()} if isinstance(v, bool) else {"number": str(v)}
        )
        ET.SubElement(cfg, "Input", name=k, **args)
    return ET.tostring(doc, encoding="unicode")


def snapshot(client, xml):
    report = client.check(xml, {})
    return report["stats"], report.get("issues", [])


# Взаимоисключающие условия проверяются разными парами.
VARIANTS = {
    2843: {"armour": ["BleedImmune"], "evasion": ["PoisonImmune"]},
    5332: {"blue": ["ChillImmune"], "red": ["IgniteImmune"], "green": ["ShockImmune"]},
}
METRICS = json.loads(CASES.with_name("rotation_metrics.json").read_text())


def case_id(case):
    return f"{case[0]}-{case[2] or case[1]}"


# Эти простые численные проверки не зависят от реализации формул в Go.
def invariants(pos, a, b):
    if pos == 665:
        return {
            "BloodExplosionCount": 4 * 0.1,
            "NearbyPhysicalExplosionDamage": 4 * 0.1 * 800 * 0.1,
        }
    if pos == 1502:
        return {"RemainingCurses": 3 - 5 // 2}
    if pos == 4985:
        return {"LifeOnHeavyStun": 0.5 * a["Life"]}
    if pos == 5580:
        return {"RotationLifeLeechGenerated": 2 * b["RotationLifeLeechGenerated"]}
    if pos == 8957:
        return {
            "MinionWitheredStacks": 4
            * 0.1
            * a["Group1SummonedAttacks"]
            / a["RotationSeconds"]
        }
    if pos == 14540:
        return {"SprintHeavyStun": 35, "RotationDisabledSeconds": 0}
    if pos == 14945:
        return {"MinionSpecialUses": 4, "MinionCooldownSeconds": 4 / 1.2}
    if pos == 15435:
        return {"ExpectedLightStuns": 5 * 0.5, "RotationDisabledSeconds": 2}
    if pos == 16330:
        return {"LifeRecoveryOnKill": 0.03 * a["Life"]}
    if pos == 26926:
        return {"ArchonProbability": 1 - 0.85 ** a["MinionCommands"]}
    if pos == 27434:
        return {"ElementalArchonActivations": 1}
    if pos == 28329:
        return {"ExpectedFragmentProjectiles": 4}
    if pos == 28408:
        return {"LifeOnReturn": 0.01 * 10 * a["Life"]}
    if pos == 30395:
        return {"ExpectedFragmentDetonations": 1.2}
    if pos == 42045:
        return {"ElementalArchonSeconds": 10, "FullDPS": b["FullDPS"] * 1.25}
    if pos == 44424:
        return {"BoostedOnslaughtSeconds": 7.5}
    if pos == 52229:
        return {"PeakOrbs": 2, "OrbDischarges": 2 * b["OrbDischarges"]}
    if pos == 52348:
        return {"RageFromTotems": 2 * 3, "TotemStunPerHit": 110}
    if pos == 53367:
        return {
            "BannerLifeRecovery": 0.08 * a["Life"],
            "BannerManaRecovery": 0.08 * a["Mana"],
        }
    if pos == 63451:
        return {"EnduranceChargesAfterStun": 2}
    return {}


def blocking(issues):
    return [i for i in issues if i["code"] not in {"estimate", "calculated", "info"}]


# При снятии условия узел остаётся в дереве. До этого сравнивались две
# сборки с одинаковым состоянием боя, здесь меняется только само событие.
INACTIVE = {
    143: ("manaFlaskUsed", "IncomingIgniteDuration", 4),
    665: ("killBlood", "BloodExplosionCount", 0),
    4985: ("rareStun", "LifeOnHeavyStun", 0),
    10612: ("archon", "IncomingFreezeDuration", 4),
    14343: ("hasDamagingAilment", "IncomingPoisonDuration", 4),
    15435: ("channelling", "ExpectedLightStuns", 5),
    16981: ("boostedSkill", "IntimidatedProbability", 0),
    28329: ("recentFragment", "ExpectedFragmentProjectiles", 1),
    28408: ("humanRecently", "LifeOnReturn", 0),
    34908: ("deflectedHit", "IncomingBleedDuration", 4),
    42045: ("shieldRechargeStarted", "ElementalArchonSeconds", 0),
    47418: ("manaFlaskUsed", "IncomingCurseDuration", 4),
    53367: ("usingBanner", "BannerManaRecovery", 0),
    64650: ("hitRecently", "ExpectedLightStuns", 5),
}


def negative_control(client, pos, xml):
    if pos not in INACTIVE:
        return []
    field, metric, want = INACTIVE[pos]
    root = ET.fromstring(xml)
    flag = root.find(f".//Input[@name='{field}']")
    if flag is None or "boolean" not in flag.attrib:
        return [f"Отсутствует условие {field}"]
    flag.set("boolean", "false" if flag.get("boolean") == "true" else "true")
    output, issues = snapshot(client, ET.tostring(root, encoding="unicode"))
    if blocking(issues) or not math.isclose(output.get(metric, 0), want, abs_tol=1e-8):
        return [
            f"После переключения {field} получено {metric} = {output.get(metric)}, ожидалось {want}. {blocking(issues)}"
        ]
    return []


def compare(pos, pair, features):
    a, b = (row["stats"] for row in pair)
    errors = []
    for row in pair:
        problems = blocking(row["issues"])
        if (
            problems
            or row["stats"].get("FullDPS", 0) <= 0
            or not all(math.isfinite(v) for v in row["stats"].values())
        ):
            errors.append(str(problems)[:300] if problems else "Недопустимый расчёт")
    for effect in features:
        metric = METRICS[effect]
        if metric not in a or math.isclose(a[metric], b.get(metric, 0), abs_tol=1e-9):
            errors.append(f"{effect} → {metric} ({b.get(metric)} → {a.get(metric)})")
        if (
            effect.endswith("Immune")
            and metric.startswith("Incoming")
            or "Cleanse" in effect
            and metric.endswith("Duration")
        ) and a.get(metric) != 0:
            errors.append(f"{metric} — состояние должно быть снято")
    for field, want in invariants(pos, a, b).items():
        if not math.isclose(a.get(field, 0), want, abs_tol=1e-8):
            errors.append(f"{field} — получено {a.get(field)}, ожидалось {want}")
    return errors


def run_case(client, case, catalog, folder, extra):
    name = case_id(case)
    features = " ".join(case[-1]).split()
    variants = VARIANTS.get(case[0], {"": features})
    if sorted(features) != sorted(k for keys in variants.values() for k in keys):
        raise ValueError(f"{name} — неполный набор условий")
    results = []
    for variant, keys in variants.items():
        key = name + ("-" + variant if variant else "")
        prefix = folder / key
        pair = []
        active_xml = ""
        for active, label in [(True, "on"), (False, "off")]:
            xml = make_xml(case, catalog, active, extra.get(name, {}), variant)
            stats, issues = snapshot(client, xml)
            prefix.with_suffix("." + label + ".xml").write_text(xml, encoding="utf-8")
            pair.append({"stats": stats, "issues": issues})
            if active:
                active_xml = xml
        prefix.with_suffix(".json").write_text(
            json.dumps(pair, ensure_ascii=False), encoding="utf-8"
        )
        gems = [g.get("gemId") for g in ET.fromstring(xml).iter("Gem")]
        errors = compare(case[0], pair, keys)
        errors.extend(negative_control(client, case[0], active_xml))
        results.append((name, key, keys, gems, pair, errors))
    return results


def run_part(args, cases, catalog, extra):
    client = Client(str(args.engine))
    try:
        return [
            r
            for case in cases
            for r in run_case(client, case, catalog, args.out, extra)
        ]
    finally:
        client.p.stdin.close()
        client.p.wait(12)


def check_positions(engine, cases):
    client = Client(str(engine))
    entries = []
    try:
        while True:
            page = call(
                client, "coverage_list", kind="scenario", offset=len(entries), limit=50
            )
            entries.extend(page["entries"])
            if len(entries) >= page["total"] or not page["entries"]:
                break
    finally:
        client.p.stdin.close()
        client.p.wait(12)
    tree = {str(e["position"]) + "-" + e.get("variant", e["group"]): e for e in entries}
    if (
        set(tree) != {case_id(c) for c in cases}
        or len(tree) != len(cases)
        or len(tree) != page["total"]
    ):
        raise ValueError("Набор проверок не совпадает с текущим деревом")

    def stats(row):
        return sorted(
            k for e in row["clientEffects"] if e.get("scenario") for k in e["stats"]
        )

    source = sorted((key, stats(row)) for key, row in tree.items())
    if (
        hashlib.sha256(json.dumps(source).encode()).hexdigest()
        != "4589f0e73bdf54301a8b42487950e2641f465df2dd9641a23d6e5eeec3b168ba"
    ):
        raise ValueError(
            "Изменились свойства позиций. Проверьте соответствие событий и сценариев"
        )
    return tree


def delta(a, b, field):
    def value(s):
        return f"{s[field]:.6g}" if field in s else "—"

    return f"{value(b)} → {value(a)}"


def report(folder, tree, results, data):
    titles = {g["id"]: g.get("ru") or g["name"] for g in data["gems"]}
    rows = [
        [
            "Позиция",
            "Вариант",
            "Узел",
            "Камни",
            "Свойство",
            "Показатель",
            "Без узла",
            "С узлом",
            "FullDPS без узла",
            "FullDPS с узлом",
            "Проверка",
        ]
    ]

    failures = [
        key + " " + msg for _, key, _, _, _, errors in results for msg in errors
    ]
    for error in failures:
        print(error)
    controls = sum(int(row[0].split("-")[0]) in INACTIVE for row in results)
    changed = set()
    lines = []
    for name, key, keys, gems, pair, errors in sorted(
        results, key=lambda r: int(r[0].split("-")[0])
    ):
        a, b = (row["stats"] for row in pair)
        title = tree[name]["name"]
        title = data.get("texts", {}).get(title) or title
        gems = [titles.get(g, g.split("/")[-1]) for g in gems]
        for prop in keys:
            field = METRICS[prop]
            rows.append(
                [
                    tree[name]["position"],
                    key,
                    title,
                    ", ".join(gems),
                    prop,
                    field,
                    b.get(field),
                    a.get(field),
                    b.get("FullDPS"),
                    a.get("FullDPS"),
                    "Ошибка" if errors else "Да",
                ]
            )
        if not math.isclose(a.get("FullDPS", 0), b.get("FullDPS", 0), rel_tol=1e-8):
            changed.add(name)
        details = "<br>".join(
            f"{METRICS[k]} {delta(a, b, METRICS[k])}" for k in dict.fromkeys(keys)
        )
        lines.append(
            f"| {key} | {title} | {', '.join(gems)} | {details} | {delta(a, b, 'FullDPS')} | {'Ошибка' if errors else 'Да'} |"
        )
    text = [
        "# Парные проверки дерева GGG 1.0.0 через MCP",
        "",
        f"Проверено позиций — {len({r[0] for r in results})}. Пар — {len(results)}. Дополнительных проверок с изменением условия — {controls}. FullDPS основной цели изменился у {len(changed)} позиций. Ошибок — {len(failures)}.",
        "",
        "В каждой строке сначала результат без узла, затем с узлом. Прочерк означает отсутствие отдельного показателя. Приведены все камни, в ротацию урона включено первое умение. Для проверки лимита сфер разряды вызывает «Цепь молний». Для проверки иссушения от зомби добавлено «Похищение сущности». Вспомогательные события и условия заданы в XML.",
        "",
        "Проверка обнаруживает изменение заданного показателя в синтетической сборке. У позиции 28254 для контрольного варианта исключается открывающий его узел 46070. У одного узла могут действовать сразу несколько свойств. Сравнение не подтверждает совпадение с клиентом игры.",
        "",
        "| Позиция и вариант | Узел | Камни | Показатели | FullDPS | Проверка |",
        "|---|---|---|---|---|---|",
        *lines,
    ]
    with (folder / "report.csv").open("w", encoding="utf-8-sig", newline="") as stream:
        csv.writer(stream).writerows(rows)
    (folder / "report.md").write_text("\n".join(text) + "\n", encoding="utf-8")
    print(text[2])
    if failures:
        raise SystemExit(1)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("engine", type=Path)
    parser.add_argument("data", type=Path)
    parser.add_argument("out", type=Path)
    parser.add_argument("--workers", type=int, default=5)
    parser.add_argument("--only", default="")
    args = parser.parse_args()
    args.out.mkdir(exist_ok=True, parents=True)
    data = json.loads(args.data.read_text(encoding="utf-8"))
    if str(data["build"]) != "27353744":
        raise ValueError("Нужен снимок клиента 27353744")
    catalog = {
        g["id"].split("SkillGem")[-1]: g["id"] for g in data["gems"] if not g["support"]
    }
    cases = json.loads(CASES.read_text())
    extra = CASES.with_name("rotation_inputs.json")
    extra = json.loads(extra.read_text()) if extra.exists() else {}
    tree = check_positions(args.engine, cases)
    if args.only:
        cases = [c for c in cases if str(c[0]) in args.only.split(",")]
    if not cases or not 1 <= args.workers <= 32:
        raise ValueError("Укажите позиции дерева и от 1 до 32 процессов")
    with concurrent.futures.ThreadPoolExecutor(args.workers) as pool:
        jobs = [
            pool.submit(run_part, args, cases[i :: args.workers], catalog, extra)
            for i in range(args.workers)
        ]
        results = [r for job in jobs for r in job.result()]
    report(args.out, tree, results, data)


if __name__ == "__main__":
    main()
