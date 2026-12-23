"""Регрессионная проверка 22 камней, изменённых в патче 1.0.0c, на уровнях 1–40 через MCP."""

import argparse
import csv
import math
from copy import deepcopy
from pathlib import Path

from gems import Client
from patch_scenarios import PAIRS, prepare
from persistent_scenarios import Checks
from support_scenarios import report, with_conditions

# Изменения каталога GGG в сборке Steam 27615557.
CHANGED = sorted(set(PAIRS) | {
    "AbyssalLivingBomb", "AscendancyBloodstalker", "AscendancySandOfTheSlums",
    "BlazingGlare", "Contagion", "ExplosiveShot", "LivingBombPlayer",
    "SpiritsOfSolerai", "SummonSpiritOfNgamahu", "Warmth", "WeaponmasterTriggeredBladePillar",
})


def scenario(cases, key):
    doc = cases.build("SkillGem" + key)
    if not doc.find(".//Gem").get("gemId").endswith("/SkillGem" + key):
        raise ValueError(f"В первом гнезде другой камень — {key}")
    if key in PAIRS:
        prepare(doc, key)
        field, _, value, _, _ = PAIRS[key]
        with_conditions(doc, {field: value})
    if key == "Eviscerate":
        with_conditions(doc, {"frenzyCharges": 3})
    return doc


def check_mana(client, doc, stats):
    # Запас заведомо избыточен только в контрольной копии XML.
    control = deepcopy(doc)
    helmet = control.find('.//Item[@id="1"]')
    helmet.text += "\n+6000 to maximum Mana"
    high, issues = report(client, control)
    if issues or high["ManaCost"] != stats["ManaCost"] or high["Group1Uses"] <= stats["Group1Uses"]:
        raise ValueError("Запас маны не объясняет пропуски применений «Вихря стрел»")
    return high["Group1Uses"]


def check_level(client, doc, key, level, quality):
    gem = doc.find(".//Gem")
    gem.set("level", str(level))
    gem.set("quality", str(quality))
    stats, issues = report(client, doc)
    label = (key, level, quality)
    if not all(map(math.isfinite, stats.values())):
        raise ValueError((label, "Показатели должны быть конечными числами"))
    metric = {"Warmth": "RecoupSeconds", "WhispersOfTheDamned": "WhispersLifeLostTotal"}.get(key, "FullDPS")
    if stats.get(metric, 0) <= 0:
        raise ValueError((label, metric, stats.get(metric)))
    control = ""
    if issues:
        if key != "TornadoShot" or issues != ["resource"]:
            raise ValueError((label, issues))
        control = check_mana(client, doc, stats)
    return (*label, metric, stats[metric], ",".join(issues), stats.get("Group1Uses", ""), control)


def run(engine, folder):
    client = Client(str(engine.resolve()))
    try:
        cases = Checks(client, folder)
        rows = []
        for key in CHANGED:
            doc = scenario(cases, key)
            for level in range(1, 41):
                for quality in (0, 20):
                    rows.append(check_level(client, doc, key, level, quality))
        with (folder / "patch-levels.csv").open("w", encoding="utf-8-sig", newline="") as out:
            writer = csv.writer(out, lineterminator="\n")
            writer.writerow(["Умение", "Уровень", "Качество", "Показатель", "Значение", "Коды",
                             "Применения", "Применения с дополнительной маной"])
            writer.writerows(rows)
        print(f"Проверено сочетаний уровня и качества — {len(rows)}")
    finally:
        client.p.stdin.close()
        client.p.wait(12)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("engine", type=Path)
    parser.add_argument("folder", type=Path)
    args = parser.parse_args()
    run(args.engine, args.folder)
