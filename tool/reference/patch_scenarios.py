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



def elapsed(client, doc, seconds):
    with_conditions(doc, {"rotationSeconds": seconds})
    stats, issues = report(client, doc)
    if issues or not all(map(math.isfinite, stats.values())):
        raise ValueError((seconds, issues))
    return stats


def verify_agony(client, doc):
    extra_skill(doc, "Metadata/Items/Gem/SkillGemFireball")
    before = elapsed(client, doc, 10)
    after = elapsed(client, doc, 13)
    if before["AgonyLifeLoss"] != 0 or before["AgonyPending"] <= 0:
        raise ValueError("Преждевременная потеря здоровья")
    if after["AgonyLifeLoss"] < before["AgonyPending"] or after["AgonyPending"] != 0:
        raise ValueError("Накопленные попадания не списаны")
    if not math.isclose(after["AgonyLastRelease"], 12.7) or after["Group1DPS"] != 0:
        raise ValueError("Неверное время окончания или повторный учёт удара")


def verify_block(client, doc):
    before = elapsed(client, doc, 1.49)
    after = elapsed(client, doc, 1.5)
    if before["TriggerEnergyGained"] != 63.5 or before["TriggerActivations"] != 0:
        raise ValueError("Проклятие сработало до третьего блока")
    if after["TriggerEnergyCapacity"] != 70 or after["TriggeredCasts"] != 1:
        raise ValueError("Проверить порог и расход энергии при блоке")
    on = elapsed(client, doc, 4)
    with_conditions(doc, {"blockRate": 0})
    off = elapsed(client, doc, 4)
    if on["FlammabilityPlayerFirstActive"] != 3 or on["FlammabilityPlayerActiveSeconds"] != 1:
        raise ValueError("Проверить задержку проклятия после третьего блока")
    if on["FullDPS"] <= off["FullDPS"] or on["RotationManaSpent"] <= off["RotationManaSpent"]:
        raise ValueError("Проверить расход маны и сопротивление цели при блоке")


TIMED = {"AscendancyInevitableAgony": verify_agony, "CastCurseOnBlock": verify_block}


def run(engine, folder):
    client = Client(str(engine.resolve()))
    rows = []
    checked = set()
    try:
        with (folder / "gems.csv").open(encoding="utf-8-sig", newline="") as src:
            for row in csv.DictReader(src):
                key = row["ID"].split("/SkillGem")[-1]
                if key not in PAIRS and key not in TIMED:
                    continue
                doc = ET.parse(folder / "xml" / row["XML"]).getroot()
                if doc.find(".//Gem").get("gemId") != row["ID"]:
                    raise ValueError(f"В XML другой камень — {key}")
                if key in TIMED:
                    TIMED[key](client, doc)
                    checked.add(key)
                else:
                    rows.append(verify(client, doc, key))
        if checked != TIMED.keys():
            raise ValueError("Нет проверок отложенной потери здоровья или проклятия при блоке")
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
