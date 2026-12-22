"""Проверка всех 113 цепочек из отчёта 7.9 и парные проверки через MCP."""

import argparse
import csv
import json
import math
from collections import Counter
from pathlib import Path
import xml.etree.ElementTree as ET

from gems import Client, ROOT, check
from effect_cases import control
from support_scenarios import with_conditions
from zero_scenarios import CONTROL

# Для каждой исполняемой цепочки меняем условие, оставляя тот же камень.
CASES = {
    "BladePlunge": ("Group1BladePlungeFinalExplosionPlayerStrikes", {"bladeOverlaps": 0}),
    "WolfPounce": ("PredatorMarks", {"chainImpactOffset": 3}),
    "BlueflameBracersFrostflame": ("Group1Strikes", {"igniteChance": 0}),
    "BlueflameBracersChargedflame": ("Group1Strikes", {"igniteChance": 0}),
    "AscendancyRedbladeForge": ("Group1RedbladeForgeFlarePlayerTriggers", {"objectStrikeRate": 0}),
    "TempestOfTheMutewind": ("Group1MutewindProjectileCopyStrikes", {"objectProjectileRate": 0}),
    "BrinerotConduit": ("Group1BrinerotLivingLightningZapPlayerTriggers", {"objectStrikeRate": 0}),
    "CastCurseOnBlock": ("FlammabilityPlayerActiveSeconds", {"blockRate": 0}),
    "Blasphemy": ("ActiveCurses", {"enemyDistance": 4}),
    "TheStarsAnswer": ("Group1RelatedObjects", {"starObservationSeconds": 0.1}),
    "WolfShred": ("Group1IceFragmentsPlayerStrikes", {"enemyFrozen": False}),
    "GravenStakes": ("Group1GravenStakesExplosionPlayerStrikes", {"rotationSeconds": 2}),
    "ShockwaveTotem": ("Group1ShockwaveTotemJaggedQuakePlayerStrikes", {"onJaggedGround": False}),
    "ArtilleryBallista": ("Group1SiegeBallistaProjectileExplodePlayerStrikes", {"ballistaExplosionSeconds": 10}),
    "RipwireBallista": ("Group1DPS", {"chainProjectiles": 3}),
    "Stormhunt": ("Group1StormshroudPlayerStrikes", {"perfectTiming": False}),
    "SiegeOfSands": ("Group1CloneSiegeOfSandsDashPlayerStrikes", {"sandStages": 0}),
    "SiegeOfTime": ("Group1SandSpent", {"timeInfusedSand": 29}),
    "VoltaicBarrier": ("Group1VoltaicBarrierTriggeredChainLightningPlayerStrikes", {"throughVoltaicBarrier": False}),
    "RainOfBlades": ("Group1Strikes", {"hitChance": 0}),
    "ChargedStaff": ("Group1Strikes", {"powerCharges": 0}),
    "SlicingWinds": ("Group1Strikes", {"frenzyCharges": 0}),
    "ShockAndAwe": ("Group1Strikes", {"initialGlory": 0}),
    "LingeringIllusion": ("Group1RemnantsCollected", {"remnantPickupSeconds": 6}),
    "TrailOfCaltrops": ("Group1Strikes", {"dodgeRollsPerSecond": 0}),
    "GrimFeast": ("Group1MinionsRevived", {"grimRemnants": 0}),
    "StoneWard": ("ChainGuardAbsorbed", {"preventedPhysicalDamage": 0}),
    "Convalescence": ("Group1Recharges", {"initialShield": 200, "incomingInterval": 20}),
    "InfernalCry": ("Group1Strikes", {"trapKillsPerSecond": 0}),
    "Intimidate": ("Group1Strikes", {"warcryPower": 0}),
    "FortifyingCry": ("Group1GuardGranted", {"warcryPower": 0}),
}
# Контроль меняет то же условие, что и при проверке нулевого урона.
# Дополнительно проверяем событие связанного действия.
for key, field in {
    "BlackPowderBlitz": "FlashBlindActiveSeconds",
    "BloodhoundsMark": "BloodMarkExplosions",
    "AncestralCry": "Group1GlorySpent",
    "IceTippedArrows": "Group1RelatedEvents",
    "AscendancyApocalypse": "Group1GlorySpent",
    "AscendancyBloodstalker": "PreyKilled",
    "CulturalBannerMaraketh": "StandardEvasionSeconds",
    "CulturalBannerKarui": "StandardArmourSeconds",
    "CulturalBannerVaal": "BloodGroundDeferred",
    "CulturalBannerKalguur": "RuneGuardAbsorbed",
    "SummonSpiritOfNgamahu": "CoveredInAshActiveSeconds",
    "Nightmare": "ShadesTransformed",
    "Duplicity": "DuplicityDodges",
    "WeaverTrap": "Group1DPS",
    "SpiritsOfSolerai": "Group1RelatedEvents",
}.items():
    CASES[key] = (field, CONTROL[key])
CASES["WolfLunarBlessing"] = ("Group1WolfLunarBlessingBeamAttackPlayerStrikes", {"rotationSeconds": 1})
CASES["HeraldOfChayula"] = ("DreamersWrathUses", {"initialDecay": 99})
CASES["HandOfChayula"] = ("DespairPlayerTriggered", {"enemyLevel": 70})
CASES["MortarCannon"] = ("Group1Mortar1Explosions", {"totemTargetDistance": 13})
# За одну секунду при пустом запасе маны чары начаты, но попадания ещё нет.
for caster in ("DemonMagus", "DeadRinger"):
    CASES[caster] = ("Group1CasterSlot2Hits", {"rotationSeconds": 1, "initialMana": 0})
for companion in ("SummonMercenaryCompanion", "AscendancySquireCompanion"):
    CASES[companion] = ("Group1CompanionStrikes", {"minionLifetime": 0.1})
CASES["EnduringLegacyReservation"] = ("WarBannerPlayerDamage.attack", {})
for name in ("WarBanner", "DefianceBanner", "DreadBanner"):
    CASES[name] = ("Group1BannerSeconds", {"initialGlory": 0, "enemyPower": 0})
for name in ("ShadowIllusion", "AscendancyVoidIllusion"):
    CASES[name] = ("Group1Strikes", {"shadeLifetime": 2})
for name in ("FragmentsOfThePast", "AscendancyFragmentsOfThePast"):
    CASES[name] = ("Group1" + name + "FragmentPlayerStrikes", {"rotationSeconds": 3})


def records():
    with (ROOT / "tool/reference/gems-7.9.csv").open() as source:
        for row in csv.DictReader(source):
            if row["Сообщения"].startswith("Не рассчитана последовательность"):
                yield row


def verify_legacy(client, doc, stats, metric):
    # Меняем вложенное знамя, сохраняя тот же резерв и атаку.
    for field in ("gemId", "skillId", "variantId"):
        doc.find(".//Skill/Gem[2]").set(field, "Metadata/Items/Gem/SkillGemDefianceBanner")
    control, issues = check(client, ET.tostring(doc, encoding="unicode"))
    if issues or control["SpiritReserved"] != stats["SpiritReserved"] or control["FullDPS"] >= stats["FullDPS"]:
        raise ValueError(f"Замена знамени должна менять урон при равном резерве — {issues}")
    if control.get(metric, 0) or stats[metric] <= 0 or control["DefianceBannerPlayerEvasion"] <= 0:
        raise ValueError("Активна неверная аура знамени")
    return metric, 0, stats[metric]


def verify_pair(client, xml, key, stats):
    metric, changes = CASES[key]
    doc = ET.fromstring(xml)
    if key == "EnduringLegacyReservation":
        return verify_legacy(client, doc, stats, metric)
    with_conditions(doc, changes)
    control, issues = check(client, ET.tostring(doc, encoding="unicode"))
    old, new = control.get(metric, 0), stats.get(metric, 0)
    if issues or new <= 0 or old != 0:
        if key != "RipwireBallista" or issues or old <= new or new <= 0:
            raise ValueError(f"{key} — {metric}, контроль {old}, опыт {new}, {issues}")
    return metric, old, new


ORDERS = {
    "SkeletalFrostMage": ("IceArmourSeconds", {}),
    "SkeletalStormMage": ("CommandHits", {"deadSkeletons": 1}),
    "SkeletalArsonist": ("CommandHits", {"deadMinionLife": 1000, "allyLifePercent": 20}),
    "SpiralingConspiracy": ("CommandHits", {"flockRavens": 10}),
    "AscendancyCorpseBeetles": ("CommandHits", {"corpseBeetles": 3}),
    "AscendancySummonWaterDjinn": ("BubbleLife", {}),
}


def verify_command(client, xml, key, stats):
    doc = ET.fromstring(xml)
    metric, conditions = ORDERS.get(key, ("CommandHits", {}))
    with_conditions(doc, dict(conditions, minionSpecial=False, minionCount=1))
    idle, _ = check(client, ET.tostring(doc, encoding="unicode"))
    with_conditions(doc, {"minionSpecial": True})
    result, issues = check(client, ET.tostring(doc, encoding="unicode"))
    cost = stats["MinionCommandManaCost"]
    if result.get("MinionCommands") != 1 or not math.isclose(result.get("MinionCommandMana", 0), cost):
        raise ValueError(f"{key} — неверное списание маны за команду {cost}, {issues}")
    field = "Group1" + metric
    if idle.get(field, 0) or idle.get("MinionCommandMana", 0) or result.get(field, 0) <= 0:
        raise ValueError(f"{key} — событие {field} не связано с командой, {issues}")
    return field, idle.get(field, 0), result[field]


def examine(client, folder, row, graph):
    gem = row["ID"]
    key = gem.split("SkillGem")[-1]
    xml = (folder / "xml" / row["XML"]).read_text()
    if ET.fromstring(xml).find(".//Gem").get("gemId") != gem:
        raise ValueError("Изменился порядок каталога")
    stats, issues = check(client, xml)
    if key in {"InternecineDraw", "ViridisWrath", "DarkInvocation"}:
        disabled, other = check(client, control(xml))
        if other or disabled != stats or [i["code"] for i in issues] != ["unavailable"]:
            raise ValueError(f"{key} — неверная обработка служебной цепочки, {issues}")
        return "служебная запись", ("Изменённых показателей", 0, 0)
    children = graph[gem][0]["linked"]
    if stats.get("LinkedActions") != len(children):
        raise ValueError(f"Пропущена часть цепочки {key}")
    if key in CASES:
        if issues:
            raise ValueError(f"{key} — {issues}")
        return "событие", verify_pair(client, xml, key, stats)
    if "MinionCommandManaCost" in stats:
        return "приспешник", verify_command(client, xml, key, stats)
    if not issues:
        raise ValueError(f"Отсутствует проверка результата {key}")
    return "частично", ("LinkedActions", "", len(children))


def audit(engine, folder):
    graph = json.loads((ROOT / "internal/domain/clientmeta/actions.json").read_text())["actions"]
    client = Client(str(engine.resolve()))
    counts = Counter()
    try:
        for row in records():
            status, details = examine(client, folder, row, graph)
            counts[status] += 1
            print(row["ID"], status, *details, sep="\t")
    finally:
        client.p.stdin.close()
        client.p.wait(15)
    if sum(counts.values()) != 113 or counts["событие"] != len(CASES) or counts["приспешник"] != 12 or counts["служебная запись"] != 3:
        raise ValueError(f"Изменилась выборка {counts}")
    print(dict(counts))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("engine", type=Path)
    parser.add_argument("folder", type=Path)
    args = parser.parse_args()
    audit(args.engine, args.folder)
