"""Проверка каждой записи снимка клиента в отдельном документе через pob_audit."""

import argparse
import csv
import json
import math
import subprocess
import xml.etree.ElementTree as ET
from collections import Counter
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from audit import Client
import effect_cases
import chain_cases
import granted_cases

ROOT = Path(__file__).resolve().parents[2]
WEAPONS = {
    "trap": "Clay Trap",
    "talisman": "Changeling Talisman",
    "staff": "Wrapped Quarterstaff",
    "mace": "Wooden Club",
    "two_hand_mace": "Felled Greatclub",
    "spear": "Hardwood Spear",
    "bow": "Shortbow",
    "axe": "Dull Hatchet",
    "crossbow": "Makeshift Crossbow",
    "dagger": "Skinning Knife",
    "sword": "Vampiric Longsword",
    "two_hand_sword": "Vampiric Longsword",
    "two_hand_axe": "Splitting Greataxe",
    "one_hand_sword": "Shortsword",
    "flail": "Splintered Flail",
    "claw": "Crude Claw",
}
IGNORE = {"estimate", "info", "calculated"}
BASE = ROOT / "testdata/native/sessions/fireball.xml"


def read_catalog(path):
    gems = json.loads(path.read_bytes())["gems"]
    rows = {g["id"]: g for g in gems}
    if (
        len(rows) != 1494
        or len(gems) != len(rows)
        or sum(g["support"] for g in gems) != 739
    ):
        raise ValueError("Нужен снимок клиента 27615557 без повторов")
    with path.open("rb") as f:
        profiles = json.loads(
            subprocess.check_output(
                ["go", "run", "./tool/gemmatrix"], cwd=ROOT, stdin=f
            )
        )
    if profiles.keys() != rows.keys():
        raise ValueError("Идентификаторы матрицы и каталога расходятся")
    return rows, profiles


def flask_gear(gear, key):
    # Контрольный инвентарь одинаков для пары с поддержкой и без неё.
    if key.endswith("Concoction") or key == "Spark":
        gear["Flask 2"] = (
            "Item Class: Mana Flasks\nRarity: NORMAL\nUltimate Mana Flask\n"
            "--------\nConsumes 10 of 75 Charges on use"
        )
    if key == "AscendancyBleedingConcoction":
        gear["Flask 1"] = (
            "Item Class: Life Flasks\nRarity: NORMAL\nUltimate Life Flask\n"
            "--------\nConsumes 10 of 40 Charges on use"
        )


def patch_equipment(gear, key):
    # Локальные условия получения умения проверяются по названию и базе.
    unique = {
        "MoltenCrash": ("Weapon 1", "Fury of the King", "Ashbark Talisman"),
        "UniqueAtziriHerald": ("Gloves", "Atziri's Acuity", "Moulded Mitts"),
        "BonespearField": ("Boots", "The Infinite Pursuit", "Bronze Greaves"),
        "CrushingFear": ("Gloves", "Horror's Flight", "Engraved Bracers"),
        "ValakosCharge": ("Body Armour", "Lightning Coil", "Ancestral Mail"),
    }
    if key in unique:
        slot, name, base = unique[key]
        gear[slot] = f"Rarity: UNIQUE\n{name}\n{base}"


def equip(doc, weapon, key=""):
    items = doc.find("Items")
    gear = {
        "Helmet": "Rarity: RARE\nTest\nShabby Hood\n--------\n+150 to Strength\n+150 to Dexterity\n+150 to Intelligence\n+150 to maximum Mana"
    }
    if key == "LiguriumSelfSacrificePlayer":
        gear["Helmet"] += "\n+700 to maximum Energy Shield"
    if key in {"ScavengedPlating", "CulturalBannerKarui"}:
        gear["Helmet"] = gear["Helmet"].replace("Shabby Hood", "Iron Crown") + "\n+100 to Armour"
    if weapon == "cyclone_swords":
        weapon = "two_hand_sword"
    if weapon in WEAPONS:
        gear["Weapon 1"] = WEAPONS[weapon]
    if key == "StaffConsecrate":
        gear["Weapon 1"] = "Sanctified Staff"
    if key == "ShatteringSpite":
        gear["Weapon 1"] = (
            "Rarity: UNIQUE\nAtziri's Contempt\nPronged Spear\n--------\n"
            "Grants Skill: Level 17 Shattering Spite\n"
            "Spear Skills inflict a Bloodstone Lance on Hit, up to a maximum of 30 on each target"
        )
    if weapon == "off_hand_spear":
        gear["Weapon 2"] = WEAPONS["spear"]
    if weapon == "sword_shield":
        gear.update({"Weapon 1": WEAPONS["one_hand_sword"], "Weapon 2": "Splintered Tower Shield"})
    if weapon and weapon.startswith("dual_"):
        kind = weapon.removeprefix("dual_")
        gear["Weapon 1"] = WEAPONS["one_hand_sword" if kind == "sword" else kind]
        gear["Weapon 2"] = {
            "sword": "Broadsword", "claw": "Pict Claw", "axe": "Hook Axe",
            "mace": "Smithing Hammer", "dagger": "Crone Knife",
        }[kind]
    if weapon == "parryshield":
        gear.update({"Weapon 1": "Shortsword", "Weapon 2": "Hardwood Targe"})
    if weapon == "shield":
        gear.update({"Weapon 1": "Wooden Club", "Weapon 2": "Splintered Tower Shield"})
    gear.update({
        "GalvanicField": {"Weapon 1": "Galvanic Wand"},
        "PoweredByVerisium": {"Boots": "Runemastered Studded Boots\nWard: 200"},
    }.get(key, {}))
    patch_equipment(gear, key)
    flask_gear(gear, key)
    for i, (slot, raw) in enumerate(gear.items(), 1):
        ET.SubElement(items, "Item", id=str(i)).text = raw
        ET.SubElement(items.find("ItemSet"), "Slot", name=slot, itemId=str(i))


def add(group, g, target=10):
    key = g["id"]
    level = min(g["levels"], key=lambda x: abs(x - target))
    ET.SubElement(
        group,
        "Gem",
        gemId=key,
        skillId=key,
        variantId=key,
        enabled="true",
        level=str(level),
        quality="0",
        statSetIndex="1",
    )


TRIGGERS = {
    "CastOnShock",
    "CastOnFreeze",
    "CastOnIgnite",
    "CastOnElementalAilment",
    "CastOnCritical",
    "CastWhileChannelling",
    "CastOnBlock",
    "CastOnMeleeKill", "CastOnMeleeStun", "CastWhenStunned", "CastWhenDamageTaken",
    "CastOnDodge", "CastOnCharmUse", "CastOnMinionDeath", "ElementalInvocation",
    "ReapersInvocation", "BarrierInvocation", "AscendancyFireSpellOnHit",
    "LightningSpellOnHit", "Spellslinger", "ManaforgedInvocation",
}


SPECIAL_SHOTS = {
    "CrossbowRequiem": {"initialAnguish": 100},
    "HailstormRounds": {"initialHailBolts": 10, "hailMinBolts": 8, "hitsPerUse": 10},
}


FORM_CASES = {
    "MoltenCrash": {"currentRage": 0}, "BearMaul": {"currentRage": 0}, "FuriousSlam": {"currentRage": 10},
    "LunarAssault": {"freezeThreshold": 500}, "WolfCrossSlash": {},
    "Rend": {"powerCharges": 1}, "WingBlast": {}, "RollingMagma": {},
}


PATCH_INPUTS = {
    "SummonMercenaryCompanion": {"baseCompanionDamage": 100, "companionAttackSeconds": 1},
    "AscendancySquireCompanion": {"baseCompanionDamage": 100, "companionAttackSeconds": 1},
    "HandOfChayula": {"enemyLevel": 30},
    "SummonBeast": {"beastSpiritCost": 60, "minionBaseHit": 100, "beastAttackSeconds": 1},
    "HyenaCackle": {"baseCompanionLife": 1000},
    "ValakosCharge": {"valakoLightningHitDamage": 166},
    "KineticOverload": {"supportChannelSeconds": 1.1, "incomingInterval": 1, "physicalHit": 20},
    "Eviscerate": {"frenzyCharges": 1},
    "MountedCharge": {"initialGlory": 100},
    "WhispersOfTheDamned": {"warcryPower": 30, "nearbyEnemies": 2},
    "AscendancyRedbladeForge": {"objectStrikeRate": 2, "slamEventRate": 1},
    "BrinerotConduit": {"objectProjectileRate": 2, "objectStrikeRate": 1},
    "TempestOfTheMutewind": {"objectProjectileGroup": 2, "slamEventRate": 1},
    "VolatileDead": {"nearbyCorpses": 3},
    "BonespearField": {"hazardsCrossed": 1, "hazardDelay": 1},
    "Spearfield": {"hazardsCrossed": 1, "hazardDelay": 1},
}


BLUE_FLAMES = {"BlueflameBracersFrostflame", "BlueflameBracersChargedflame"}


SKILL_CONDITIONS = {
    "FungalTerrain": dict(hazardsCrossed=1, hazardDelay=1),
    "SuperchargedSlam": dict(superchargedSlamStages=3),
    "GalvanicField": dict(enemyAilmentThreshold=1, nearbyEnemies=5),
    "DarkPact": dict(minionLifeBase=1000),
    "HeraldOfChayula": dict(initialDecay=100, dreamersWrathAtDecay=100, nearbyEnemies=2),
    "HeraldOfPlague": dict(baseKills=2, plaguePoisonedKills=2, nearbyEnemies=3,
                           plaguePoisonDPS=50, plaguePoisonRemaining=1.5),
    "UniqueAtziriHerald": dict(baseKills=2, bloodLossOnKill=200, nearbyEnemies=2),
    "AscendancyHollowResonance": dict(critChance=100),
    "ShatteringSpite": dict(initialBloodstoneLances=10),
    "ScrapCollector": dict(rotationSeconds=20),
    "AscendancyPoisonousConcoction": dict(targetPoisonStacks=2),
    "DarkEffigy": dict(effigyChaosDebuffs=1),
}


def conditions(key, tags, support=None):
    # Отражение возможно только на цели в пределах уровня проклятия.
    level = 20 if support and support["id"].endswith("/SupportGemAtzirisAllure") else 70
    c = {"enemyLevel": level, "campaignSpirit": 100, "rotationSeconds": 10}
    c.update(SKILL_CONDITIONS.get(key, {}))
    if key in {"Snipe", "GatheringStorm", "TempestBell", "PerfectStrike",
               "GasArrow", "PoisonBurstArrow", "DetonatingArrow"}:
        c["hitChance"] = 100
    if key in FORM_CASES:
        c.update(hitChance=100, **FORM_CASES[key])
    c.update(SPECIAL_SHOTS.get(key, {}))
    if "IceCrystal" in tags:
        c["iceCrystalDelay"] = 1
    if "ThrowsTrap" in tags:
        c.update(
            trapSecondaryHits=1,
            trapDelay=0.5,
            freezeThreshold=500,
            electrocutionThreshold=500,
        )
    if "Minion" in tags:
        c["minionCount"] = 2
    if "Warcry" in tags:
        c["enduranceChargeRate"] = 1
    if key == "CastCurseOnBlock":
        c["blockRate"] = 2
    if key in TRIGGERS:
        c["triggerEnergyRate"] = 200
    return c


def extra_skill(doc, gem_id):
    group = ET.SubElement(
        doc.find(".//SkillSet"), "Skill", enabled="true", mainActiveSkill="1",
        includeInFullDPS="true",
    )
    add(group, {"id": gem_id, "levels": [10]})


GRANTED_CASES = {
    "AscendancyLifeRemnants": ("Witch", "Blood Mage", "1", "2", "54447,59822,8415"),
    "AscendancyElementalStorm": ("Sorceress", "Stormweaver", "7", "1", "54447,40721,65413,12882"),
}


def granted_trigger(doc, key):
    base, branch, class_id, branch_id, path = GRANTED_CASES[key]
    doc.find("Build").attrib.update(className=base, ascendClassName=branch)
    doc.find("Tree/Spec").attrib.update(classId=class_id, ascendClassId=branch_id, nodes=path)
    extra_skill(doc, "Metadata/Items/Gems/SkillGemArc")
    config = doc.find(".//ConfigSet")
    ET.SubElement(config, "Input", name="ascendancyTrials", number="1")
    if key == "AscendancyLifeRemnants":
        ET.SubElement(config, "Input", name="collectLifeRemnants", boolean="true")
    else:
        ET.SubElement(config, "Input", name="critChance", number="100")


def dart_trigger(doc):
    doc.find("Build").attrib.update(className="Shadow", ascendClassName="Infiltrator")
    doc.find("Tree/Spec").attrib.update(
        classId="4", ascendClassId="2", nodes="44683,45406,56451,38263"
    )
    extra_skill(doc, "Metadata/Items/Gems/SkillGemConcussiveTrap")
    ET.SubElement(doc.find(".//ConfigSet"), "Input", name="ascendancyTrials", number="1")


def weapon_for(key, profile):
    if key in {"AscendancyRedbladeForge", "BrinerotConduit", "TempestOfTheMutewind",
               "MountedCharge", "BonespearField"}:
        return "mace"
    if key in {"ParryQuarterstaff", "CrushingFear"}:
        return "staff"
    if key == "BlazingVortex":
        return "bow"
    if key == "AscendancyHollowResonance":
        return "staff"
    if key == "FrozenLocus":
        return "staff"
    if key in granted_cases.GIFT_PAIRS:
        return granted_cases.GIFT_PAIRS[key][0]
    if key in {"HammerOfTheGods", "GuillotineDrop", "AscendancyManifestWeapon"}:
        return "mace"
    if key in {"SpearOfSolaris", "RighteousDescent"}:
        return "spear"
    if key in {"PhantasmalArrow", "ElectrocutingArrow"}:
        return "bow"
    if key in {"Sandblast", "WeaponmasterTriggeredBladePillar", "TriggeredBuriedBladeFromFrenzyCharge"}:
        return "sword"
    if key in {"ShieldCharge", "ShieldThrowParryDash", "ResonatingShield"}:
        return "shield"
    if key in granted_cases.GUARDS:
        return granted_cases.GUARDS[key]
    if key in granted_cases.ARMED:
        return "mace"
    if key in FORM_CASES:
        return "talisman"
    return chain_cases.WEAPONS.get(key, profile.get("weapon"))


COMPANION_SKILLS = {
    "GalvanicField": "Gems/SkillGemArc",
    "WolfLunarBlessing": "Gem/SkillGemLunarAssault",
    "RagingSpirits": "Gem/SkillGemFireball",
    "TempestOfTheMutewind": "Gem/SkillGemFireball",
    "Detonate": "Gems/SkillGemConcussiveTrap",
    "ScrapCollector": "Gem/SkillGemGasGrenade",
    "TempestBell": "Gems/SkillGemIceStrike",
    "AscendancyHollowResonance": "Gems/SkillGemIceStrike",
}


def prepare_hazards(doc, key):
    if key == "FungalTerrain":
        for key_name in ("fungalMushroomContact", "fungalSporeContact"):
            ET.SubElement(doc.find(".//ConfigSet"), "Input", name=key_name, boolean="true")


def prepare_equipment(doc, key, tags, weapon):
    if "ThrowsTrap" in tags or key in {"AscendancyDartTraps", "Detonate"}:
        weapon = "trap"
    if key in {"HeraldOfIce", "UniqueHeraldOfIce", "HeraldOfThunder", "UniqueHeraldOfThunder"}:
        weapon = "bow"
        for name, count in (("heraldShatters", 2), ("heraldShockedKills", 2), ("heraldFollowUps", 3)):
            ET.SubElement(doc.find(".//ConfigSet"), "Input", name=name, number=str(count))
    if key == "PlayerDefault2HMace":
        weapon = "two_hand_mace"
    prepare_hazards(doc, key)
    if key=="FlameEffigy":
        ET.SubElement(doc.find(".//ConfigSet"),"Input",name="enemyIgnited",boolean="true")
    if key == "AscendancyDartTraps":
        dart_trigger(doc)
    if key in COMPANION_SKILLS:
        extra_skill(doc, "Metadata/Items/" + COMPANION_SKILLS[key])
    if key == "ScrapCollector":
        weapon = "crossbow"
    equip(doc, weapon, key)


ARMOUR_CASES = {
    "UruksSmelting": ("ArmourBreaker", {"enemyArmour": 430}),
    "RendingApex": ("Perforate", {"enemyArmour": 266}),
    "Tumult": ("Perforate", {"enemyArmour": 35, "frenzyCharges": 3}),
    "Corrosion": ("Perforate", {"enemyArmour": 35, "poisonChance": 100}),
    "BrittleArmour": ("IceStrike", {"enemyArmour": 12, "freezeThreshold": 1}),
    "BreachlordsRift": ("IceStrike", {"enemyArmour": 120, "freezeThreshold": 1}),
    "StyrnsFerocity": ("ShieldWall", {"enemyArmour": 35}),
}


ELECTRIC_CASES = {"ProlongedElectrocution": 1, "NeuralOverload": 200}


THORNS_CASES = ("Barbs", "BarbsTwo", "BarbsThree", "QuillBurst")


GROUND_CASES = {"JaggedGround": None, "JaggedGroundTwo": "AftershockThree", "UnstableGround": "JaggedGround"}


def insert_source(doc, source):
    group = doc.find(".//Skill")
    target = group.findall("Gem")[-1]
    group.remove(target)
    add(group, {"id": "Metadata/Items/Gems/SupportGem" + source, "levels": [1]})
    group.append(target)


def combat_conditions(doc, support):
    if not support:
        return
    key = support["id"].split("SupportGem")[-1]
    # Ресурсы и пороги задаются самой проверочной сборкой и остаются
    # одинаковыми при выключении и удалении поддержки.
    if key in {"ScouringFlame", "RunicExtraction"}:
        chain_cases.grant_ward(doc)
    if key == "Derange":
        doc.find("Items/Item").text += "\n+500 to maximum Energy Shield"
    inputs = {
        "Battershout": {"enemyArmour": 1000, "enemyArmourBreak": 1000, "enemyArmourBreakRemaining": 5},
        "Stunforged": {"enemyHeavyStunThreshold": 10, "heavyStunDuration": 2},
        "GloriousCarnage": {"trapKillsPerSecond": 5},
        "BhatairsVengeance": {"currentRage": 20, "freezeThreshold": 5},
        "HelbrymsHide": {"physicalHit": 60, "incomingInterval": .5},
        "AncestralAdvantage": {"hitChance": 100},
        "CracklingBarrier": {"physicalHit": 20, "incomingInterval": .5},
        "Frostfire": {"igniteChance": 100},
        "EternalFlameThree": {"critChance": 100, "igniteChance": 50},
        "Volatility": {"critChance": 20},
        "ArbitersIgnition": {"enemyAilmentThreshold": 10},
        "ImpactShockwave": {"enemyHeavyStunThreshold": 25},
        "ZerphisLegacy": {"initialGlory": 50},
        "MeginordsPride": {"initialGlory": 30},
        "MinionInstability": {"minionLifeBase": 1000, "nearbyCorpses": 4, "minionLossPerSecond": 100},
        "EssenceHarvest": {"minionLifetime": 2, "initialMana": 0},
        "LastGasp": {"minionLifetime": 3},
        "TecrodsRevenge": {"minionLifetime": 3},
        "Deathmarch": {"minionLifetime": 3, "alliedMinionsInRange": 2,
                       "alliedMinionLife": 500, "alliedMinionMissingLife": 300},
        "StompingGround": {"travelFootsteps": 2},
        "Caltrops": {"hazardsCrossed": 1},
        "Brambleslam": {"hazardsCrossed": 3, "hazardDelay": 0.4},
        "Crater": {"fissuresOnTarget": 2},
        "XibaquasRending": {"nearbyCorpses": 4, "corpseLife": 1000},
        "ExplosiveGrowth": {"bloomsOnTarget": 1},
        "ExplosiveGrowthTwo": {"bloomsOnTarget": 1},
        "ShockingRift": {"shockedForRift": 5, "electrocutedForRift": 1},
        "FlamePillar": {"enemyIgniteDPS": 200, "igniteRemainingSeconds": 5},
        "GarukhansResolve": {"baseCombo": 12},
    }
    if key in {"InfernalLegion", "InfernalLegionTwo", "InfernalLegionThree"}:
        inputs[key] = {"minionLifeBase": 1000, "nearbyCorpses": 4, "minionLifetime": 3}
    checks = {"AncestralAdvantage":"enemyParried","CracklingBarrier":"incomingMelee","Frostfire": "enemyFrozen", "Commandment": "minionSpecial", "KurgalsLeash": "minionSpecial", "VolatilePower": "empoweredAttack"}
    if key in checks:
        ET.SubElement(doc.find(".//ConfigSet"), "Input", name=checks[key], boolean="true")
    if key in {"MorrigansInsight", "FlamePillar"}:
        field = "enemyFrozen" if key == "MorrigansInsight" else "enemyIgnited"
        ET.SubElement(doc.find(".//ConfigSet"), "Input", name=field, boolean="true")
    for name, value in inputs.get(key, {}).items():
        ET.SubElement(doc.find(".//ConfigSet"), "Input", name=name, number=str(value))


def support_spell_conditions(doc, key):
    params = {}
    if key == "AtzirisAllure":
        ET.SubElement(doc.find(".//ConfigSet"), "Input", name="enemyCursedByYou", boolean="true")
    if key == "EchoingCry":
        params = {"warcryStartDistance": 0, "warcryMovementRate": 5, "warcryPower": 40}
    if key == "VruunsAftermath":
        params = {"warcryPower": 20, "wallSegments": 5}
        ET.SubElement(doc.find(".//ConfigSet"), "Input", name="enemyPrimedForStun", boolean="true")
        extra_skill(doc, "Metadata/Items/Gems/SkillGemFrostWall")
    if key in {"EmpoweredSparks", "EmpoweredSparksTwo"}:
        extra_skill(doc, "Metadata/Items/Gem/SkillGemFireball")
        params = {"enemyLifePct": 5, "grantedProjectilesOnTarget": 2}
    if key in {"Figurehead", "KhatalsRejuvenation"}:
        params = {"remnantAllies": 2, "trapKillsPerSecond": 4, "iceCrystalDelay": 1}
        extra_skill(doc, "Metadata/Items/Gems/SkillGemFrostWall")
    if key == "CreepingChill":
        params["powerCharges"] = 3
    if key == "Quench":
        params["frenzyCharges"] = 3
    if key == "CrazedMinionsTwo":
        params["freezeThreshold"] = 40
        ET.SubElement(doc.find(".//ConfigSet"), "Input", name="minionsRevivedRecently", boolean="true")
    if key == "TulsAvalanche":
        params["blockRate"] = 2
    return params


def support_combat_conditions(doc, key, params):
    if key == "Syzygy":
        for field in ("enemyBrokenArmour", "enemyIgnited", "enemyPrimedForStun"):
            ET.SubElement(doc.find(".//ConfigSet"), "Input", name=field, boolean="true")
        params = {"physicalHit": 100, "incomingInterval": 1}
    if key == "Tear":
        params["baseKills"] = 6
        ET.SubElement(doc.find(".//ConfigSet"), "Input", name="enemyBleeding", boolean="true")
    if key == "KulemaksDominion":
        params["offeringOverlaps"] = 1
    if key == "GreatwolfsBane":
        params["grantedProjectilesOnTarget"] = 2
        ET.SubElement(doc.find(".//ConfigSet"), "Input", name="enemyPrimedForStun", boolean="true")
    if key == "LunarBombardment":
        params = {"enemyLifePct": 5, "grantedProjectilesOnTarget": 2}
    if key in {"InnerRage", "DarkTorture"}:
        params["initialDarkness"] = 30
    if key == "InnerRage":
        params["currentRage"] = 0
        ET.SubElement(doc.find(".//ConfigSet"), "Input", name="inStealth", boolean="true")
    return params


def support_conditions(doc, key):
    params = support_spell_conditions(doc, key)
    params = support_combat_conditions(doc, key, params)
    params.update({"AmanamusTithe": {"enemyLifePct": 2}, "Gambleshot": {"nearbyEnemies": 2}}.get(key, {}))
    if key in ARMOUR_CASES:
        params = {"hitChance": 100, **ARMOUR_CASES[key][1]}
    if key in GROUND_CASES:
        params = {"hitChance": 100, "enduranceCharges": 3}
        if GROUND_CASES[key]:
            insert_source(doc, GROUND_CASES[key])
    if key in ELECTRIC_CASES:
        params = {"hitChance": 100, "electrocutionThreshold": ELECTRIC_CASES[key]}
    if key == "RicochetThree":
        insert_source(doc, "Scattershot")
    if key in THORNS_CASES:
        params = {"baseThorns": 20, "hitChance": 100, "enemyArmour": 0, "incomingHits": 1}
        ET.SubElement(doc.find(".//ConfigSet"), "Input", name="incomingMelee", boolean="true")
    for name, val in params.items():
        ET.SubElement(doc.find(".//ConfigSet"), "Input", name=name, number=str(val))


def build(main, profile, support=None, level=10):
    doc = ET.parse(BASE)
    doc.find("Build").set("level", "90")
    skill = doc.find(".//Skill")
    skill.remove(skill.find("Gem"))
    skill.set("includeInFullDPS", "true")
    key = main["id"].split("SkillGem")[-1]
    tags = profile.get("tags", [])
    add(skill, main, level)
    if key in {"DemonMagus", "DeadRinger"}:
        add(skill, {"id": "Metadata/Items/Gems/SkillGemIceNova", "levels": [10]})
    if key == "Blasphemy":
        add(skill, {"id": "Metadata/Items/Gems/SkillGemFlammability", "levels": [10]})
        ET.SubElement(doc.find(".//ConfigSet"), "Input", name="enemyDistance", number="0.5")
    if key in {"SummonMercenaryCompanion", "AscendancySquireCompanion"}:
        add(skill, {"id": "Metadata/Items/Gem/SkillGemPlayerDefault1HMace", "levels": [10]})
    if key == "HandOfChayula":
        for item in ("SnipersMark", "Despair"):
            add(skill, {"id": "Metadata/Items/Gems/SkillGem" + item, "levels": [10]})
    if key == "MortarCannon":
        add(skill, {"id": "Metadata/Items/Gem/SkillGemExplosiveGrenade", "levels": [10]})
    if key == "EnduringLegacyReservation":
        add(skill, {"id": "Metadata/Items/Gem/SkillGemWarBanner", "levels": [10]})
    if key == "WeaverTrap":
        for trap in ("FireTrap", "ConcussiveTrap"):
            add(skill, {"id": "Metadata/Items/Gems/SkillGem" + trap, "levels": [10]})
    if key == "CastCurseOnBlock":
        add(skill, {"id": "Metadata/Items/Gems/SkillGemFlammability", "levels": [10]})
        extra_skill(doc, "Metadata/Items/Gem/SkillGemFireball")
    if key in TRIGGERS:
        spell = "Metadata/Items/Gem/SkillGemFireball"
        if key == "LightningSpellOnHit":
            spell = "Metadata/Items/Gems/SkillGemArc"
        add(skill, {"id": spell, "levels": [10]})
    if support:
        add(skill, support)
        support_conditions(doc, support["id"].split("SupportGem")[-1])
    if key in {"Snipe", "GatheringStorm", "PerfectStrike"}:
        ET.SubElement(doc.find(".//ConfigSet"), "Input", name="perfectTiming", boolean="true")
    if key in GRANTED_CASES:
        granted_trigger(doc, key)
    prepare_equipment(doc, key, tags, weapon_for(key, profile))
    if key in {"ConductiveRunes", "AscendancyConductiveRunes"}:
        chain_cases.grant_ward(doc)
    if key in {"AscendancyCommandWaterDjinnESRecharge", "AscendancyMeditate"}:
        doc.find(".//Item").text += "\n+300 to maximum Energy Shield"
    chain_cases.prepare(doc, key, extra_skill)
    event_key = "TamedCompanion" if key == "TameBeast" and support else key
    granted_cases.prepare(doc, event_key)
    if key in granted_cases.GIFT_PAIRS:
        extra_skill(doc, "Metadata/Items/" + granted_cases.GIFT_PAIRS[key][1])
    if key in {"TriskelionCascade", "Refutation", "EternalMarch", "AnimusExchange", "Leylines", "AscendancyLeylines", "HollowShell", "RemnantsOfKalguur", "AscendancyRemnantsOfKalguur"}:
        chain_cases.grant_ward(doc)
    if key == "VolcanicFissure":
        extra_skill(doc, "Metadata/Items/Gems/SkillGemEarthshatter")
    if key == "MoltenForge":
        extra_skill(doc, "Metadata/Items/Gems/SkillGemArmourBreaker")
    if key == "VoltaicMark":
        extra_skill(doc, "Metadata/Items/Gems/SkillGemArc")
        add(doc.findall(".//Skill")[-1], {"id": "Metadata/Items/Gems/SupportGemElectrocute", "levels": [1]})
    if key == "AscendancyTimeSnap":
        extra_skill(doc, "Metadata/Items/Gems/SkillGemFrostBomb")
    if key in granted_cases.SPELL_PAIRS:
        partner = "Gem/SkillGemFireball"
        if support and support["id"].endswith("SupportGemKulemaksDominion"):
            partner = "Gems/SkillGemIceNova"
        extra_skill(doc, "Metadata/Items/" + partner)
    if key == "Sacrifice":
        extra_skill(doc, "Metadata/Items/Gem/SkillGemProfaneRitual")
    if key in {"PainOffering", "Sacrifice", "EternalMarch"}:
        extra_skill(doc, "Metadata/Items/Gems/SkillGemSkeletalReaver")
    combat_conditions(doc, support)
    if key == "StaffConsecrate":
        ET.SubElement(doc.find(".//ConfigSet"), "Input", name="onConsecratedGround", boolean="true")
    params = conditions(key, tags, support)
    if key == "SkeletalBrute":
        params["campaignSpirit"] = 108
    if key == "SummonSpectre":
        params.update(spectreSpiritCost=45, minionBaseHit=100, spectreAttackSeconds=1.5)
    if key == "CorpseCloud":
        params.update(corpseLife=1000, nearbyCorpses=1)
    if key in BLUE_FLAMES:
        extra_skill(doc, "Metadata/Items/Gem/SkillGemFireball")
        params.update(igniteChance=100, enemyAilmentThreshold=100, freezeThreshold=20, electrocutionThreshold=40)
    params.update(PATCH_INPUTS.get(key, {}))
    if key == "GlacialBolt" and support and support["id"].endswith(
            ("GemHoarfrost", "GemCreepingChill", "GemCrystallineShards", "GemSplinteringIce")):
        params["iceCrystalDelay"] = 1
    if key == "Sacrifice":
        params["minionCount"] = 1
    if support and support["id"].endswith("/SupportGemCorruptingCryThree"):
        # При одном заряде в секунду жизнь заканчивается раньше боя.
        # Этот вариант проверяется отдельно в TestCryBloodBudget.
        params["enduranceChargeRate"] = 0.5
    for name, val in params.items():
        ET.SubElement(doc.find(".//ConfigSet"), "Input", name=name, number=str(val))
    effect_cases.prepare(doc, key, support["id"].split("SupportGem")[-1] if support else "", insert_source)
    return ET.tostring(doc.getroot(), encoding="unicode")


def check(client, xml):
    r = client.check(xml, {})
    doc = ET.fromstring(xml)
    groups = doc.findall(".//Skill")
    active = groups[0].find("Gem").get("gemId")
    paired = {*BLUE_FLAMES, *COMPANION_SKILLS, "CastCurseOnBlock", "VolcanicFissure", "MoltenForge", "EternalMarch", "VoltaicMark", "AscendancyTimeSnap", "AscendancyDartTraps", "PainOffering",
              *granted_cases.SPELL_PAIRS, *granted_cases.GIFT_PAIRS, *GRANTED_CASES, *chain_cases.ATTACKS}
    expected = 2 if active.split("/SkillGem")[-1] in paired else 1
    if active.endswith("/SkillGemSeismicCry") and doc.find(".//Input[@name='wallSegments']") is not None:
        expected = 2
    if active.endswith("/SkillGemKillingPalm") and doc.find(".//Input[@name='grantedProjectilesOnTarget']") is not None:
        expected = 2
    if active.endswith("/SkillGemSanguineRevelry") and doc.find(".//Input[@name='remnantAllies']") is not None:
        expected = 3
    if active.endswith(("/SkillGemCulturalBannerKarui", "/SkillGemSacrifice")):
        expected = 3
    if r["groups"] != expected or len(groups) != expected:
        raise ValueError(f"Ожидалось групп {expected}, в документе {len(groups)}, в расчёте {r['groups']}")
    if any(not math.isfinite(x) for x in r["stats"].values()):
        raise ValueError("Обнаружен бесконечный показатель расчёта или NaN")
    return r["stats"], [i for i in r.get("issues", []) if i["code"] not in IGNORE]


def batch(engine, folder, entries):
    client = Client(str(engine))
    try:
        for i, key, xml in entries:
            (folder / f"{i:04}.xml").write_text(xml, encoding="utf-8")
            yield key, check(client, xml)
    finally:
        client.p.stdin.close()
        client.p.wait(15)


def run(args, entries):
    folder = args.out / "xml"
    folder.mkdir(parents=True, exist_ok=True)

    def worker(i):
        return list(batch(args.engine, folder, entries[i :: args.workers]))

    with ThreadPoolExecutor(args.workers) as pool:
        return dict(
            pair for rows in pool.map(worker, range(args.workers)) for pair in rows
        )


# Эти пары проверяют конкретное действие. Для остальных выбор идёт по фильтру GGG.
# При расширении каталога сохраняем исходное умение, если пара по-прежнему
# допустима. Специализированные сценарии ниже заменяют её явно.
def baseline_pairs():
    with Path(__file__).with_name("gems-7.7.csv").open(newline="", encoding="utf-8") as stream:
        return {r["ID"].split("/SupportGem")[-1]: r["Умение"].split("/SkillGem")[-1]
                for r in csv.DictReader(stream)
                if "/SupportGem" in r["ID"] and "/SkillGem" in r["Умение"]}


PAIRS = {
    **baseline_pairs(),
    "AmanamusTithe": "PowerSiphon",
    "Gambleshot": "Fireball",

    **dict.fromkeys(("KhatalsRejuvenation", "Figurehead"), "SanguineRevelry"),
    "EmpoweredSparks": "KillingPalm",
    "EmpoweredSparksTwo": "KillingPalm",
    "LunarBombardment": "CullTheWeak",
    "GreatwolfsBane": "Boneshatter",
    "ShatteringParry": "Parry",
    "StyrnsMountain": "Parry",
    "BhatairsVengeance": "IceStrike",
    "GloriousCarnage": "ShockAndAwe",
    **dict.fromkeys(("Commandment", "KurgalsLeash"), "SkeletalSniper"),
    **dict.fromkeys(("Dissipate", "DissipateTwo", "Magnetism", "Interlude", "InterludeTwo",
                     "InterludeThree", "AdditionalRemnant", "AdditionalRemnantTwo"),
                    "AscendancyLifeRemnants"),
    **dict.fromkeys(("StompingGround", "OpeningMove"), "GatheringStorm"),
    **dict.fromkeys(("Flow", "DelayedGratification", "DreamersKnell"), "TempestBell"),
    **dict.fromkeys(("Despoiler", "Domain", "DomainTwo", "DomainThree", "Rime",
                     "Suffuse", "CloudOfVipers"), "AscendancyPoisonousConcoction"),
    "ColdMastery": "AscendancyShatteringConcoction",
    **dict.fromkeys(GROUND_CASES, "VaultingImpact"),
    **dict.fromkeys(ELECTRIC_CASES, "VoltaicGrenade"),
    # Сравнение с предыдущим снимком сохраняет исходное умение, даже когда
    # первым подходящим в каталоге становится другая стрела.
    "Alignment": "IceShot",
    "AlignmentTwo": "IceShot",
    "AlignmentThree": "IceShot",
    "ChargedShots": "IceShot",
    "ChargedShotsTwo": "IceShot",
    "Nadir": "CrushingEarth",
    "TitanicArrows": "LightningRod",
    **{key: "Perforate" for key in THORNS_CASES},
    "AilithLineage": "TempestBell",
    "Perfection": "Snipe",
    "WindowOfOpportunity": "Snipe",
    "WindowOfOpportunityTwo": "Snipe",
    "PerfectedEndurance": "Snipe",
    **{key: skill for key, (skill, _) in ARMOUR_CASES.items()},
    "Ambrosia": "Spark",
    "AmbrosiaTwo": "Spark",
    "Concoct": "AscendancyBleedingConcoction",
    "ConcoctTwo": "AscendancyBleedingConcoction",
    "Capacitor": "ElementalInvocation",
    "CrescendoThree": "Perforate",
    "OpenWound": "Perforate",
    "OpenWoundTwo": "Perforate",
    "Rage": "Perforate",
    "RageTwo": "Perforate",
    "RageThree": "Perforate",
    "EnergyRetention": "CastOnBlock",
    "Impetus": "CastOnBlock",
    "ImpetusTwo": "CastOnBlock",
    "SpellEcho": "IceNova",
    "Precision": "GhostDance",
    "PrecisionTwo": "GhostDance",
    "Clarity": "GhostDance",
    "ClarityTwo": "GhostDance",
    "Vitality": "GhostDance",
    "VitalityTwo": "GhostDance",
    "Overabundance": "OrbOfStorms",
    "OverabundanceTwo": "OrbOfStorms",
    "Unleash": "OrbOfStorms",
    "Crescendo": "Perforate",
    "LivingLightning": "Arc",
    "LivingLightningTwo": "Arc",
    "StaticShock": "Arc",
    "ToxicResidue": "PoisonTrap",
    "ScatteredFragments": "FreezingTrap",
    "Multitrap": "ConcussiveTrap",
    "Glaciation": "FreezingTrap",
    "FrostNexus": "FreezingTrap",
}


def best(options, results, support):
    name = support.split("SupportGem")[-1]
    preferred = effect_cases.SUPPORT[name][0] if name in effect_cases.SUPPORT else PAIRS.get(name)
    if preferred:
        for key in options:
            if key.endswith("/SkillGem" + preferred):
                return key

    def rank(key):
        stats, issues = results[key]
        return (
            key.split("SkillGem")[-1] in TRIGGERS,
            key.endswith("SkillGemArchmage"),
            bool(issues),
            stats.get("FullDPS", 0) <= 0,
            not key.endswith(("SkillGemFireball", "SkillGemPerforate", "SkillGemArc")),
            key,
        )

    return min(options, key=rank)


def changed_stats(stats, old):
    # При переходе от среднего урона к сумме отдельных ударов возможна
    # погрешность сложения. Пропущенное поле при этом отличается от нуля.
    return sorted(
        key for key in stats.keys() | old.keys()
        if key not in stats or key not in old
        or not math.isclose(stats[key], old[key], rel_tol=1e-12, abs_tol=1e-10)
    )


def summary(stats, old, issues, support, matched, changed):
    if not matched:
        return "нет подходящей группы"
    if issues:
        return "есть ограничения"
    if not support:
        return (
            "есть урон" if stats.get("FullDPS", 0) > 0 else "нет прямой проверки урона"
        )
    if "FullDPS" in changed and (stats.get("FullDPS", 0) or old.get("FullDPS", 0)):
        return "изменился FullDPS"
    if changed:
        return "изменились другие показатели"
    return "нет изменения"


def report_fields(index, key, gem, eligible, entry, old, changed):
    issues = entry["issues"]
    return [
        f"{index:04}.xml",
        key,
        gem["ru"] or gem["name"],
        "поддержка" if gem["support"] else "умение",
        entry["main"],
        len(eligible) if gem["support"] else "",
        entry["state"],
        old.get("FullDPS", ""),
        entry["stats"].get("FullDPS", 0),
        " ".join(changed),
        " ".join(sorted({x["code"] for x in issues})),
        " | ".join(x["message"] for x in issues),
    ]


def report(out, rows, profiles, targets, results, controls):
    counts = Counter()
    details = {}
    with (out / "gems.csv").open("w", encoding="utf-8", newline="") as stream:
        writer = csv.writer(stream, lineterminator="\n")
        writer.writerow(
            [
                "XML",
                "ID",
                "Камень",
                "Тип",
                "Умение",
                "Совместимых",
                "Результат",
                "FullDPS без поддержки",
                "FullDPS",
                "Изменения",
                "Коды",
                "Сообщения",
            ]
        )
        for i, (key, g) in enumerate(rows.items(), 1):
            main = targets.get(key, key)
            stats, issues = results[key]
            old = controls[key][0] if g["support"] else {}
            eligible = profiles[key].get("eligible", [])
            changed = changed_stats(stats, old) if old else []
            state = summary(
                stats, old, issues, g["support"], not g["support"] or bool(eligible), changed
            )
            if key in effect_cases.UNOBTAINABLE:
                if eligible or {issue["code"] for issue in issues} != {"unavailable"}:
                    raise ValueError(f"Проверьте доступность {key}: {issues}")
                state = "нельзя получить"
            elif effect_cases.unavailable(g):
                state = "служебная запись"
            counts[state] += 1
            details[key] = {
                "main": main,
                "stats": stats,
                "issues": issues,
                "state": state,
            }
            writer.writerow(
                report_fields(i, key, g, eligible, details[key], old, changed)
            )
    (out / "details.json").write_text(
        json.dumps(details, ensure_ascii=False, allow_nan=False), encoding="utf-8"
    )
    print(json.dumps(counts, ensure_ascii=False, indent=2))


def support_controls(xml, key):
    # Набор условий, предметов и других камней одинаков в обеих копиях.
    doc = ET.fromstring(xml)
    group = doc.find(".//Skill")
    gem = group.findall("Gem")[-1]
    if gem.get("gemId") != key:
        raise ValueError(f"В первой группе отсутствует поддержка {key}")
    gem.set("enabled", "false")
    disabled = ET.tostring(doc, encoding="unicode")
    group.remove(gem)
    return disabled, ET.tostring(doc, encoding="unicode")


def verify(args, rows, profiles, targets, results):
    cases = []
    for i, (key, g) in enumerate(rows.items(), 1):
        if not g["support"]:
            if effect_cases.selected(g):
                xml = effect_cases.control(build(g, profiles[key]))
                cases.append((3 * len(rows) + i, (key, "off"), xml))
            cases.append((len(rows) + i, key, build(g, profiles[key], level=1)))
            continue
        main = targets[key]
        active = build(rows[main], profiles[main], g)
        disabled, absent = support_controls(active, key)
        cases.append((len(rows) + i, key, disabled))
        if absent != build(rows[main], profiles[main]):
            cases.append((2 * len(rows) + i, (key, "absent"), absent))
    controls = run(args, cases)
    changed = Counter()
    for key in rows:
        stats = controls[key][0]
        if key not in targets:
            changed["уровень меняет показатели"] += stats != results[key][0]
            continue
        baseline = controls.get((key, "absent"), results[targets[key]])
        if stats != baseline[0]:
            raise ValueError(f"Отключённый камень меняет расчёт {key}")
        changed["отключённые поддержки"] += 1
    print(dict(changed))
    return controls


def audit(args):
    rows, profiles = read_catalog(args.catalog)
    active = [
        (i, k, build(g, profiles[k]))
        for i, (k, g) in enumerate(rows.items(), 1)
        if not g["support"]
    ]
    results = run(args, active)
    print("Проверено умений", len(results), flush=True)
    targets = {}
    cases = []
    for i, (key, g) in enumerate(rows.items(), 1):
        if not g["support"]:
            continue
        # Если подходящей группы нет, отдельно помечаем отрицательный контроль.
        main = best(profiles[key].get("eligible", list(results)), results, key)
        targets[key] = main
        cases.append((i, key, build(rows[main], profiles[main], g)))
    results.update(run(args, cases))
    controls = verify(args, rows, profiles, targets, results)
    report(args.out, rows, profiles, targets, results, controls)
    effect_cases.verify(rows, results, controls, args.out)


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    for name in ["engine", "catalog", "out"]:
        p.add_argument(name, type=Path)
    p.add_argument("--workers", type=int, default=6, choices=range(1, 25))
    audit(p.parse_args())
