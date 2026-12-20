"""Явные условия для проверки цепочек. В настройки пользователя они не попадают."""

import xml.etree.ElementTree as ET

WEAPONS = {
    "WolfLunarBlessing": "talisman", "HandOfChayula": "staff", "MortarCannon": "crossbow",
    "WolfShred": "talisman", "GravenStakes": "crossbow",
    "ShockwaveTotem": "mace", "ArtilleryBallista": "crossbow", "RipwireBallista": "crossbow",
    "Stormhunt": "spear", "SiegeOfSands": "sword", "SiegeOfTime": "sword",
    "FragmentsOfThePast": "mace", "AscendancyFragmentsOfThePast": "mace",
    "VoltaicBarrier": "bow", "RainOfBlades": "bow", "ShadowIllusion": "dagger",
    "AscendancyVoidIllusion": "dagger", "TrailOfCaltrops": "dagger",
    "ChargedStaff": "staff", "SlicingWinds": "sword", "ShockAndAwe": "mace",
    "InfernalCry": "mace", "Intimidate": "mace", "FortifyingCry": "shield",
    "EnduringLegacyReservation": "mace", "WarBanner": "mace", "DefianceBanner": "mace", "DreadBanner": "mace",
}
ATTACKS = {
    "ChargedStaff": "Gems/SkillGemIceStrike", "SlicingWinds": "Gem/SkillGemPlayerDefault2HSword",
    "FortifyingCry": "Gem/SkillGemShieldWall", "RainOfBlades": "Gems/SkillGemLightningArrow",
    "VoltaicBarrier": "Gems/SkillGemLightningArrow",
}
for skill in ("ShockAndAwe", "Intimidate", "InfernalCry", "EnduringLegacyReservation", "WarBanner", "DefianceBanner", "DreadBanner"):
    ATTACKS[skill] = "Gems/SkillGemArmourBreaker"

INPUTS = {
    "WolfShred": {"enemyFrozen": True},
    "GravenStakes": {"initialStakes": 5, "enemyPower": 2},
    "Stormhunt": {"perfectTiming": True},
    "ShockwaveTotem": {"onJaggedGround": True},
    "SiegeOfTime": {"timeInfusedSand": 30},
    "VoltaicBarrier": {"throughVoltaicBarrier": True},
    "ChargedStaff": {"powerCharges": 3},
    "SlicingWinds": {"frenzyCharges": 3},
    "ShockAndAwe": {"initialGlory": 50},
    "InfernalCry": {"warcryPower": 30, "trapKillsPerSecond": 1},
    "Intimidate": {"warcryPower": 30},
    "FortifyingCry": {"warcryPower": 30},
    "LingeringIllusion": {"dodgeRollsPerSecond": 1, "shadeLifetime": 1},
    "TrailOfCaltrops": {"dodgeRollsPerSecond": 1},
    "ShadowIllusion": {"dodgeRollsPerSecond": 1, "shadeLifetime": 0.5},
    "AscendancyVoidIllusion": {"dodgeRollsPerSecond": 1, "shadeLifetime": 0.5},
    "Convalescence": {"initialShield": 0, "incomingInterval": 1, "physicalHit": 35, "hitRecently": True},
    "StoneWard": {"preventedPhysicalDamage": 500, "incomingInterval": 1, "physicalHit": 35},
    "GrimFeast": {"deadMinionLife": 200, "grimRemnants": 4},
}
for skill in ("WarBanner", "DefianceBanner", "DreadBanner"):
    INPUTS[skill] = {"initialGlory": 90, "enemyPower": 10}


WEAPONS.update({
    "BladePlunge": "two_hand_sword", "WolfPounce": "talisman", "AscendancyBloodstalker": "dagger", "IceTippedArrows": "bow",
    "AncestralCry": "mace", "Nightmare": "dagger", "Duplicity": "dagger", "WeaverTrap": "trap",
})
ATTACKS.update({
    "IceTippedArrows": "Gems/SkillGemLightningArrow", "AncestralCry": "Gems/SkillGemArmourBreaker",
    "SpiritsOfSolerai": "Gem/SkillGemFireball", "SummonSpiritOfNgamahu": "Gem/SkillGemFireball",
})
INPUTS.update({
    "BlackPowderBlitz": {"dodgeRollsPerSecond": 1},
    "BloodhoundsMark": {"enemyHeavyStunSeconds": 2},
    "AncestralCry": {"initialGlory": 100, "stepsPerSecond": 12},
    "AscendancyApocalypse": {"initialGlory": 100},
    "AscendancyBloodstalker": {"preyKillSeconds": 2},
    "Nightmare": {"initialGlory": 100, "nightmareShades": 2},
    "Duplicity": {"incomingInterval": 2, "physicalHit": 35},
    "SummonSpiritOfNgamahu": {"ancestralFireSpell": True},
    "AscendancyCorpseBeetles": {"minionSpecial": True, "corpseBeetles": 3},
    "AscendancySummonSandDjinn": {"minionSpecial": True},
    "AscendancySummonFireDjinn": {"minionSpecial": True},
    "AscendancySupportingFire": {"minionSpecial": True},
})
STANDARDS = {"CulturalBanner" + k for k in ("Maraketh", "Karui", "Vaal", "Kalguur")}
for skill in STANDARDS:
    WEAPONS[skill] = "mace"
    ATTACKS[skill] = "Gem/SkillGemWarBanner"
    INPUTS[skill] = {"initialGlory": 100, "enemyPower": 10, "physicalHit": 100, "incomingInterval": 1}
INPUTS["CulturalBannerKalguur"]["runeContact"] = True
INPUTS["CulturalBannerMaraketh"]["bannerCrossed"] = True
INPUTS["CulturalBannerKarui"]["warcryPower"] = 30


def grant_ward(doc):
    doc.find("Build").attrib.update(className="Shadow", ascendClassName="Infiltrator")
    doc.find("Tree/Spec").attrib.update(
        classId="4", ascendClassId="2", nodes="44683,45406,13317,15622"
    )
    ET.SubElement(doc.find(".//ConfigSet"), "Input", name="ascendancyTrials", number="1")
    body = "Rarity: RARE\nTest\nRusted Cuirass\n--------\n+500 to Armour"
    ET.SubElement(doc.find("Items"), "Item", id="3").text = body
    ET.SubElement(doc.find("Items/ItemSet"), "Slot", name="Body Armour", itemId="3")


def prepare(doc, key, extra_skill):
    config = doc.find(".//ConfigSet")
    if key in WEAPONS:
        ET.SubElement(config, "Input", name="hitChance", number="100")
    if key in ATTACKS:
        extra_skill(doc, "Metadata/Items/" + ATTACKS[key])
    if key in {"FragmentsOfThePast", "AscendancyFragmentsOfThePast", "VoltaicBarrier", "RainOfBlades"}:
        grant_ward(doc)
    if key == "CulturalBannerKarui":
        extra_skill(doc, "Metadata/Items/Gems/SkillGemIntimidate")
    if key == "TheStarsAnswer":
        doc.find("Items/Item").text += "\n+10000 to maximum Mana"
    if key == "Convalescence":
        doc.find("Items/Item").text += "\n+200 to maximum Energy Shield"
    for name, value in INPUTS.get(key, {}).items():
        kind = "boolean" if isinstance(value, bool) else "number"
        ET.SubElement(config, "Input", name=name, **{kind: str(value).lower()})
