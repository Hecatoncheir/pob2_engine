"""Проверка последовательностей выстрелов, гранат и меток через MCP."""

import argparse
import csv
import math
from pathlib import Path
import xml.etree.ElementTree as ET

from support_scenarios import Client, report, with_conditions


# Уровень камней, самострел и характеристики берутся из отчёта gems.py.
# Числа описывают события ротации. Проверять только изменение DPS недостаточно.
CASES = [
    ("HighVelocityRounds", {"enemyBrokenArmour": True},
     {"Group1HighVelocityRoundsArmourBrokenPlayerStrikes": 7}),
    ("FragmentationRounds", {"enemyFrozen": True},
     {"Group1FragmentationRoundsFreezeShatterPlayerStrikes": 7}),
    ("PermafrostBolts FragmentationRounds", {"freezeThreshold": 1},
     {"FreezeCount": 4, "Group2FragmentationRoundsFreezeShatterPlayerStrikes": 3}),
    ("PermafrostBolts", {"boltFragments": 50},
     {"MergedFragments": 10, "Group1Strikes": 7}),
    ("IncendiaryShot RapidShot", {"initialHeat": 5}, {"Group1HeatedShots": 1}),
    ("RapidShot IncendiaryShot", {"initialHeat": 6},
     {"HeatSpent": 10, "HeatRemaining": 0, "Group2HeatedShots": 2}),
    ("RapidShot ClusterGrenade", {"initialHeat": 4}, {"HeatSpent": 5}),
    ("ClusterGrenade", {"initialHeat": 4, "clusterGrenadeHits": 1},
     {"HeatSpent": 0, "Group1ClusterGrenadeMiniPlayerStrikes": 1}),
    ("IceShards", {"iceShardWait": 2}, {"Group1IceShardsShardPlayerStrikes": 28}),
    ("PlasmaBlast", {}, {"Group1FirstHitSeconds": 3.425, "Group1PlasmaBlastExplosionPlayerStrikes": 0}),
    ("PlasmaBlast", {"plasmaWall": True}, {"Group1PlasmaBlastExplosionPlayerStrikes": 2}),
    ("SiegeCascade", {"rotationSeconds": 2.6}, {"Group1Strikes": 1, "Group1SiegeCascadeExplodePlayerStrikes": 0}),
    ("GalvanicShards", {"enemyShocked": True}, {"Group1ShockburstShardsExplosionPlayerStrikes": 7}),
    ("StormblastBolts ShockburstRounds", {}, {"StormboltsChained": 6, "StormboltsPending": 6}),
    ("HailstormRounds", {"initialHailBolts": 0}, {"Group1HailBoltsFired": 24, "Group1Strikes": 21}),
    ("CrossbowRequiem", {"initialAnguish": 0}, {"Group1Strikes": 0, "FullDPS": 0}),
    ("CrossbowRequiem", {"initialAnguish": 0, "rotationSeconds": 35},
     {"Group1RequiemActivations": 1, "Group1Strikes": 32}),
    ("FlashGrenade ExplosiveShot", {}, {"FlashBlindActiveSeconds": 5.37619047619}),
    ("SulphiteGrenade ExplosiveShot", {}, {"SulphiteResistancePct": 15, "SulphiteActiveSeconds": 7.130952381}),
    ("SulphiteGrenade ExplosiveShot", {"outsideSulphite": True}, {"SulphiteActiveSeconds": 0}),
    ("OilGrenade", {}, {"OilSlowSeconds": 7.566666667, "OilBurnSeconds": 0}),
    ("OilGrenade ExplosiveShot", {"oilImpactSeconds": 0}, {"OilBurnSeconds": 7.130952381}),
    ("PermafrostBolts +ChanceToFreeze", {"freezeThreshold": 1000000}, {"ChanceFreezeCount": 1}),
    ("PermafrostBolts +SpreadingFrost", {"freezeThreshold": 1, "nearbyEnemies": 2},
     {"FreezeCount": 3, "NearbyChillApplications": 6}),
    ("PermafrostBolts EternalMark", {"freezeThreshold": 1},
     {"FreezingMarkActivations": 2, "FreezingMarkConsumedAt": 5.7}),
    ("PermafrostBolts ChargedMark", {"freezeThreshold": 1}, {"ShockedGroundActiveSeconds": 6}),
    ("PermafrostBolts MarkOfSiphoning", {"freezeThreshold": 1000000},
     {"RotationManaLeechGenerated": None, "RotationLifeLeechGenerated": 0}),
    ("PermafrostBolts MarkOfSiphoningTwo", {"freezeThreshold": 1000000},
     {"RotationManaLeechGenerated": None, "RotationLifeLeechGenerated": None}),
]


def build(files, names, inputs):
    primary, *others = names.split()
    doc = ET.parse(files[primary]).getroot()
    for name in others:
        group = ET.parse(files[name.lstrip("+")]).find(".//Skill")
        if name.startswith("+"):
            doc.find(".//Skill").append(group.findall("Gem")[-1])
        else:
            doc.find(".//SkillSet").append(group)
    with_conditions(doc, {"hitChance": 100, "rotationSeconds": 10, **inputs})
    return doc


def verify(client, files, names, inputs, expected):
    stats, issues = report(client, build(files, names, inputs))
    if issues:
        raise ValueError(f"{names} — {issues}")
    for key, value in expected.items():
        actual = stats.get(key, 0)
        valid = actual > 0 if value is None else math.isclose(actual, value, abs_tol=1e-7)
        if not valid:
            raise ValueError(f"{names} {inputs} — {key} {actual}, ожидалось {value}")
    print(names, inputs, round(stats.get("FullDPS", 0), 4))


def run(engine, folder):
    with (folder / "gems.csv").open(encoding="utf-8") as data:
        files = {row["ID"].split("/")[-1].removeprefix("SkillGem").removeprefix("SupportGem"):
                 folder / "xml" / row["XML"] for row in csv.DictReader(data)}
    client = Client(str(engine.resolve()))
    try:
        for case in CASES:
            verify(client, files, *case)
    finally:
        client.p.stdin.close()
        client.p.wait(15)
    print("Проверено сценариев", len(CASES))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("engine", type=Path)
    parser.add_argument("folder", type=Path)
    args = parser.parse_args()
    run(args.engine, args.folder)
