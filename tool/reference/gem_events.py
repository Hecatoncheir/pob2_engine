"""Проверка событий боя через MCP на документах аудита gems.py."""

import argparse
import csv
from pathlib import Path
import xml.etree.ElementTree as ET

from gems import Client
from support_scenarios import report, with_conditions


def compare(client, files, name, stat, low, high, *, extra=None, automatic=False, expected=None):
    doc = ET.parse(files[name]).getroot()
    if extra:
        doc.find(".//SkillSet").append(ET.parse(files[extra]).find(".//Skill"))
    if automatic:
        config = doc.find(".//ConfigSet")
        config.remove(config.find("Input[@name='triggerEnergyRate']"))
    values = []
    for inputs in (low, high):
        with_conditions(doc, inputs)
        stats, issues = report(client, doc)
        if issues:
            raise ValueError((name, inputs, issues))
        values.append(stats.get(stat, 0))
    if expected is not None and values != expected:
        raise ValueError((name, stat, values, expected))
    if not values[1] > values[0]:
        raise ValueError((name, stat, values))
    print(name, stat, *values)


def run(engine, folder):
    with (folder / "gems.csv").open(encoding="utf-8", newline="") as stream:
        files = {row["ID"].split("/")[-1]: folder / "xml" / row["XML"]
                 for row in csv.DictReader(stream)}
    client = Client(str(engine.resolve()))
    try:
        for name, key, rate in [
            ("CastOnDodge", "dodgeMetresPerSecond", 3),
            ("CastOnMeleeKill", "meleeKillsPerSecond", 10),
            ("CastOnMeleeStun", "meleeHeavyStunsPerSecond", 4),
            ("CastWhenStunned", "playerStunsPerSecond", 30),
            ("CastOnCharmUse", "charmChargesPerSecond", 20),
            ("CastOnMinionDeath", "minionDefenceLostPerSecond", 100),
        ]:
            compare(client, files, "SkillGem" + name, "TriggeredCasts",
                    {key: 0}, {key: rate}, automatic=True)
        for name, key, low, high in [
            ("DarkEffigy", "effigyChaosDebuffs", 1, 2),
            ("FlameEffigy", "enemyIgnited", False, True),
            ("FangsOfFrost", "enemyParried", False, True),
        ]:
            compare(client, files, "SkillGem" + name, "FullDPS", {key: low}, {key: high})
        basic = "SkillGemPlayerDefault"
        ready = {"usedReadied": True}
        for name in ("SwordSword", "1HSword", "2HSword", "SwordShield"):
            compare(client, files, basic + name, "Group1ReadiedWaves", {}, ready)
        compare(client, files, basic + "2HSword", "Group1ReadiedDiskHits",
                {**ready, "onSandStance": True, "sandDiskContactSeconds": 0.3},
                {**ready, "onSandStance": True, "sandDiskContactSeconds": 1.4})
        compare(client, files, basic + "SwordShield", "FullDPS",
                ready, {**ready, "onBloodStance": True})
        compare(client, files, basic + "DaggerDagger", "Group1Strikes",
                {"inStealth": False}, {"inStealth": True})
        compare(client, files, basic + "SpearThrow", "Group1SpearExplosions",
                {"frenzyCharges": 0}, {"frenzyCharges": 1})
        compare(client, files, "SkillGemIceNova", "FullDPS",
                {"freezeThreshold": 100000}, {"freezeThreshold": 1},
                extra="SkillGemFreezingMark")
        compare(client, files, "SkillGemIceNova", "HeartOfIceActive",
                {"presenceDistance": 30}, {"presenceDistance": 1},
                extra="SkillGemHeartOfIce")
        compare(client, files, "SupportGemTulsAvalanche", "Group1BrokenSeals",
                {"blockRate": 0}, {"blockRate": 2})
        timed_cases(client, files)
        arrow_cases(client, files)
        thorn_cases(client, files)
        ground_cases(client, files)
        spectral_cases(client, files)
        granted_cases(client, files)
        grenade_cases(client, files)
    finally:
        client.p.stdin.close()
        client.p.wait(15)


def timed_cases(client, files):
    for name in ("Snipe", "PerfectStrike", "GatheringStorm"):
        compare(client, files, "SkillGem" + name, "FullDPS",
                {"perfectTiming": False}, {"perfectTiming": True})
    compare(client, files, "SkillGemSnipe", "Group1FrozenExplosions",
            {"enemyFrozen": False}, {"enemyFrozen": True}, expected=[0, 1])
    compare(client, files, "SkillGemSnipe", "ManaCost",
            {"supportChannelSeconds": 1}, {"supportChannelSeconds": 2}, expected=[25, 50])
    compare(client, files, "SkillGemGatheringStorm", "Group1GatheringStormExplodePlayerTriggers",
            {"nearbyEnemies": 0}, {"nearbyEnemies": 1})
    compare(client, files, "SkillGemTempestBell", "Group1TempestBellShockwavePlayerDPS",
            {"bellFireAilments": 0}, {"bellFireAilments": 1})
    compare(client, files, "SkillGemTempestBell", "Group1BellsDetonated",
            {"perfectTiming": False, "baseCombo": 4}, {"perfectTiming": True, "baseCombo": 4},
            extra="SkillGemGatheringStorm", expected=[0, 1])


def arrow_cases(client, files):
    early = {"supportChannelSeconds": 0.5}
    full = {"supportChannelSeconds": 2}
    for key, values in [
        ("DetonatingStages", [1, 4]),
        ("DetonatingGainFire", [120, 480]),
        ("ManaCost", [7, 31]),
    ]:
        compare(client, files, "SkillGemDetonatingArrow", key, early, full, expected=values)
    for key in ("Group1GasExplosions", "Group1GasArrowGasExplosionPlayerDPS"):
        compare(client, files, "SkillGemGasArrow", key, early, full, extra="SkillGemDetonatingArrow")
    compare(client, files, "SkillGemPoisonBurstArrow", "FullAilmentDPS",
            {"hitChance": 0}, {"hitChance": 100})


def grenade_cases(client, files):
    for stat, expected in (("OrdnanceSpent", [0, 1]), ("Group2Uses", [10, 11])):
        compare(client, files, "SkillGemScrapCollector", stat,
                {"skipRemnants": True}, {"skipRemnants": False}, expected=expected)
    before, after = {"rotationSeconds": 1}, {"rotationSeconds": 10}
    compare(client, files, "SkillGemGasGrenade", "Group1GasClouds",
            before, after, expected=[0, 6])
    compare(client, files, "SkillGemGasGrenade", "Group1GasExplosions",
            before, after, extra="SkillGemExplosiveShot", expected=[0, 3])
    compare(client, files, "SkillGemVoltaicGrenade", "Electrocutions",
            {"hitChance": 0, "electrocutionThreshold": 1},
            {"hitChance": 100, "electrocutionThreshold": 1}, expected=[0, 1])
    compare(client, files, "SkillGemClusterGrenade", "Group1ClusterGrenadeMiniPlayerStrikes",
            {"clusterGrenadeHits": 0}, {"clusterGrenadeHits": 3}, expected=[0, 3])
    compare(client, files, "SkillGemClusterGrenade", "FullDPS",
            {"consumedHeat": False}, {"consumedHeat": True})


def granted_cases(client, files):
    storm = "SkillGemAscendancyElementalStorm"
    blood = "SkillGemAscendancyLifeRemnants"
    compare(client, files, storm, "Group1Uses", {"critChance": 0}, {"critChance": 100}, expected=[0, 3])
    compare(client, files, blood, "LifeRemnantsRestored",
            {"collectLifeRemnants": False}, {"collectLifeRemnants": True}, expected=[0, 336])
    for key, stat in [(blood, "LifeRemnantsGranted"), (storm, "ElementalStormDPS")]:
        doc = ET.parse(files[key]).getroot()
        doc.find("Build").set("ascendClassName", "None")
        doc.find("Tree/Spec").attrib.update(ascendClassId="0", nodes="54447")
        stats, issues = report(client, doc)
        if "unsupported" not in issues or stats.get(stat, 0) != 0:
            raise ValueError((key, stat, issues, stats.get(stat)))


def spectral_cases(client, files):
    for suffix, shots in [("Twinshot", 12), ("Volley", 5), ("Staggershot", 1)]:
        compare(client, files, "SupportGemSpectral" + suffix, "Group1SpectralFired",
                {"rotationSeconds": 1}, {"rotationSeconds": 10}, expected=[0, shots])


def ground_cases(client, files):
    empty, full = {"enduranceCharges": 0}, {"enduranceCharges": 3}
    compare(client, files, "SupportGemJaggedGround", "Group1JaggedSlams",
            empty, full, expected=[0, 3])
    compare(client, files, "SupportGemUnstableGround", "FullDPS", empty, full)


def thorn_cases(client, files):
    for name in ("Barbs", "BarbsTwo", "BarbsThree", "QuillBurst"):
        stat = "Group1QuillBurstDamage" if name == "QuillBurst" else "Group1BarbsDamage"
        compare(client, files, "SupportGem" + name, stat,
                {"incomingMelee": False}, {"incomingMelee": True})
    compare(client, files, "SupportGemBarbs", "Group1BarbsHits",
            {"hitChance": 0}, {"hitChance": 100}, expected=[0, 4])


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("engine", type=Path)
    parser.add_argument("folder", type=Path)
    args = parser.parse_args()
    run(args.engine, args.folder)
