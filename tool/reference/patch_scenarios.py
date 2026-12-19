"""Парные проверки механик патча 1.0.0c на сценариях из gems.py."""

import argparse
import csv
import math
import xml.etree.ElementTree as ET
from pathlib import Path

from gems import Client, extra_skill
from support_scenarios import report, with_conditions

# Условия до и после меняют только указанное событие. Для вихря исходный
# снаряд поглощается, поэтому копирование может уменьшить урон по одной цели.
PAIRS = {
    "KineticOverload": ("kineticTargetAngle", 31, 30, "KineticBlasts", 8),
    "WhispersOfTheDamned": ("warcryPower", 0, 30, "WhispersEmpowered", 6),
    "MountedCharge": ("mountedObstacle", False, True, "MountedBannersPlaced", 1),
    "AscendancyRedbladeForge": ("objectStrikeRate", 0, 2, "Group1RedbladeForgeFlarePlayerTriggers", 11),
    "PerfectDraw": ("perfectTiming", False, True, "Group1PerfectDrawSlashPlayerTriggers", 4),
    "BlazingVortex": ("aimVortex", False, True, "VortexRings", 3),
    "RagingSpirits": ("fireboltHits", 0, 3, "RagingSpiritsSummoned", 9),
    "BrinerotConduit": ("objectStrikeRate", 0, 1, "Group1BrinerotLivingLightningZapPlayerTriggers", 25),
    "Eviscerate": ("frenzyCharges", 0, 1, "Group1Strikes", 3),
    "TempestOfTheMutewind": ("slamEventRate", 0, 1, "Group1MutewindTempestSnowballPlayerTriggers", 8),
    "TornadoShot": ("aimVortex", False, True, "VortexRings", 6),
}


def prepare(doc, key):
    # Прочность общая для обеих реакций. Изолируем один источник контакта.
    if key == "AscendancyRedbladeForge":
        with_conditions(doc, {"slamEventRate": 0})
    if key in {"BrinerotConduit", "TempestOfTheMutewind"}:
        with_conditions(doc, {"objectProjectileRate": 0})
    if key in ("BlazingVortex", "TornadoShot"):
        extra_skill(doc, "Metadata/Items/Gem/SkillGemPoisonBurstArrow")
    if key == "RagingSpirits":
        extra_skill(doc, "Metadata/Items/Gem/SkillGemFireball")
        with_conditions(doc, {"fireInfusions": 1})
    if key == "WhispersOfTheDamned":
        items = doc.find("Items")
        ET.SubElement(items, "Item", id="10").text = "Vampiric Longsword"
        ET.SubElement(items.find("ItemSet"), "Slot", name="Weapon 1", itemId="10")
        extra_skill(doc, "Metadata/Items/Gems/SkillGemPerforate")


def measure(client, doc, key, field, value):
    with_conditions(doc, {field: value})
    stats, issues = report(client, doc)
    if set(issues) - {"unsupported"}:
        raise ValueError((key, issues))
    if not all(map(math.isfinite, stats.values())):
        raise ValueError(f"{key} — неконечное значение")
    return stats, issues


def verify(client, doc, key):
    field, off, on, metric, expected = PAIRS[key]
    prepare(doc, key)
    before, _ = measure(client, doc, key, field, off)
    after, issues = measure(client, doc, key, field, on)
    if after.get(metric) != expected:
        raise ValueError((key, metric, after.get(metric), expected))
    old, new = before.get("FullDPS", 0), after.get("FullDPS", 0)
    if new <= 0 or math.isclose(new, old):
        raise ValueError((key, old, new))
    if field != "aimVortex" and new < old:
        raise ValueError((key, "Ожидался рост урона", old, new))
    if key == "WhispersOfTheDamned":
        loss = after["WhispersLifeLostPerOtherTarget"]
        if loss <= 0 or not math.isclose(2 * loss, after["WhispersLifeLostTotal"]):
            raise ValueError("Нарушена передача потери здоровья двум другим целям")
    return [key, field, off, on, metric, expected, old, new, " ".join(sorted(set(issues)))]


def run(engine, folder):
    client = Client(str(engine.resolve()))
    rows = []
    try:
        with (folder / "gems.csv").open(encoding="utf-8-sig", newline="") as src:
            for row in csv.DictReader(src):
                key = row["ID"].split("/SkillGem")[-1]
                if key not in PAIRS:
                    continue
                doc = ET.parse(folder / "xml" / row["XML"]).getroot()
                if doc.find(".//Gem").get("gemId") != row["ID"]:
                    raise ValueError(f"В XML другой камень — {key}")
                rows.append(verify(client, doc, key))
        if {r[0] for r in rows} != PAIRS.keys() or len(rows) != len(PAIRS):
            raise ValueError("Проверены не все приоритетные механики")
        with (folder / "patch.csv").open("w", encoding="utf-8", newline="") as out:
            writer = csv.writer(out, lineterminator="\n")
            writer.writerow(["Умение", "Условие", "Было", "Стало", "Показатель", "Ожидание", "FullDPS до", "FullDPS после", "Коды"])
            writer.writerows(rows)
        print(f"Проверено пар патча — {len(rows)}")
    finally:
        client.p.stdin.close()
        client.p.wait(12)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("engine", type=Path)
    parser.add_argument("folder", type=Path)
    args = parser.parse_args()
    run(args.engine, args.folder)
