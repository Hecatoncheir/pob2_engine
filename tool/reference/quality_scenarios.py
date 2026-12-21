"""Сравнение качества с нулевым на одном уровне. Работает на XML из gems.py."""

import argparse
import csv
import json
import math
import xml.etree.ElementTree as ET
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from gems import Client, IGNORE, ROOT, extra_skill
from patch_scenarios import PAIRS, prepare
from support_scenarios import with_conditions

# Входные условия только для контрольных примеров выданных умений.
GEAR = {
    "GalvanicField": ("Weapon 1", "Galvanic Wand"),
    "AscendancyHollowFocus": ("Weapon 1", "Wooden Club"),
    "CracklingPalm": ("Gloves", "Rarity: UNIQUE\nThunderfist\nUtility Wraps"),
    "PoweredByVerisium": ("Boots", "Runemastered Studded Boots\nWard: 200"),
    "FangsOfAgnar": ("Weapon 1", "Rarity: UNIQUE\nAgnar\nVampiric Longsword"),
    "TasaliosCharge": ("Weapon 1", "Rarity: UNIQUE\nRiptide\nSeaglass Spear"),
    "PerfectSquall": ("Weapon 1", "Rarity: UNIQUE\nWindripper\nGreatbow"),
    "InfernalStep": ("Weapon 1", "Rarity: UNIQUE\nOro's Sacrifice\nTwilight Longsword\nNo Physical Damage\nAdds 100 to 100 Fire Damage"),
    "TearThroughReality": ("Weapon 1", "Rarity: UNIQUE\nBenevolence\nCommander Sword"),
    "BatwingBrume": ("Weapon 1", "Rarity: UNIQUE\nBelmund's Bane\nWinged Dagger"),
    "MaligarosPerfection": ("Weapon 1", "Wooden Club\nPhysical Damage: 100-100"),
}
INPUTS = {
    "GalvanicField": {"galvanicFieldAttached": True},
    "WyvernDevour": {"nearbyCorpses": 1},
    "TasaliosCharge": {"actionTravel": 5, "enemyFrozen": True, "enemyPower": 10},
    "PerfectSquall": {"perfectTiming": True},
    "BatwingBrume": {"batwingContact": 1},
    "BladeVortex": {"enemyImpales": 1},
    "MaligarosPerfection": {"ascendancyTrials": 3, "enemyDistance": 6, "enemyImpales": 1},
}


def scenario(doc, key):
    if key in GEAR:
        slot, text = GEAR[key]
        items = doc.find("Items")
        item = items.find("Item[@id='2']")
        if item is None:
            item = ET.SubElement(items, "Item", id="2")
            ET.SubElement(items.find("ItemSet"), "Slot", name=slot, itemId="2")
        item.text = text
    if key in GEAR or key in INPUTS:
        with_conditions(doc, {"hitChance": 100, "critChance": 0, **INPUTS.get(key, {})})
    if key == "CracklingPalm":
        extra_skill(doc, "Metadata/Items/Gem/SkillGemPlayerDefaultUnarmed")
    if key in PAIRS:
        prepare(doc, key)
        field, _, value, _, _ = PAIRS[key]
        with_conditions(doc, {field: value})
    if key == "Eviscerate":
        with_conditions(doc, {"frenzyCharges": 3})


def measure(client, doc, gem, quality):
    gem.set("quality", str(quality))
    data = client.check(ET.tostring(doc, encoding="unicode"), {})
    if not data["stats"] or not all(map(math.isfinite, data["stats"].values())):
        raise ValueError(gem.attrib)
    return data["stats"], [issue for issue in data["issues"] if issue["code"] not in IGNORE]


def pair(client, doc, gem, level, quality):
    gem.set("level", str(level))
    before, initial = measure(client, doc, gem, 0)
    after, issues = measure(client, doc, gem, quality)
    changed = sorted(k for k in before.keys() | after.keys()
                     if not math.isclose(before.get(k, 0), after.get(k, 0), rel_tol=1e-8, abs_tol=1e-8))
    added = [i for i in issues if i not in initial]
    warnings = [i["message"] for i in added if gem.get("gemId") in i["message"] and "качеств" in i["message"].lower()]
    return {
        "Уровень": level, "Качество": quality, "Предупреждения качества": " | ".join(warnings),
        "FullDPS при 0": before.get("FullDPS", ""), "FullDPS": after.get("FullDPS", ""),
        "Изменения": " ".join(changed), "Все новые сообщения": " | ".join(i["message"] for i in added),
    }


def check_batch(engine, folder, batch):
    client = Client(str(engine.resolve()))
    rows = []
    try:
        for record in batch:
            doc = ET.parse(folder / "xml" / record["XML"]).getroot()
            gem = doc.find(".//Gem")
            if gem.get("gemId") != record["ID"]:
                raise ValueError(record["XML"])
            scenario(doc, record["ID"].split("SkillGem")[-1])
            for level, quality in [(int(gem.get("level")), 20), (20, 10)]:
                result = pair(client, doc, gem, level, quality)
                rows.append({k: record[k] for k in ("XML", "ID", "Камень", "Результат")} | result)
    finally:
        client.p.stdin.close()
        client.p.wait(15)
    return rows


def has_quality(chains):
    return any(value for chain in chains for action in [chain["root"], *chain.get("linked", [])]
               for value in action.get("quality", {}).values())


def select_catalog(folder):
    graph = json.loads((ROOT / "internal/domain/clientmeta/actions.json").read_bytes())["actions"]
    with (folder / "gems.csv").open(encoding="utf-8-sig", newline="") as stream:
        catalog = list(csv.DictReader(stream))
    if {r["ID"] for r in catalog} != graph.keys() or len(catalog) != len(graph):
        raise ValueError("Для сверки нужен полный каталог текущего снимка")
    limited = {r["ID"] for r in catalog if r["Результат"] == "есть ограничения"}
    tests = [r for r in catalog if r["Результат"] not in {"служебная запись", "нельзя получить"} and has_quality(graph[r["ID"]])]
    return tests, limited


def run(engine, folder, workers):
    tests, limited = select_catalog(folder)
    with ThreadPoolExecutor(workers) as pool:
        jobs = [pool.submit(check_batch, engine, folder, tests[n::workers]) for n in range(workers)]
        rows = [r for job in jobs for r in job.result()]
    rows.sort(key=lambda r: (r["XML"], r["Качество"]))
    with (folder / "quality.csv").open("w", encoding="utf-8-sig", newline="") as stream:
        writer = csv.DictWriter(stream, fieldnames=rows[0])
        writer.writeheader()
        writer.writerows(rows)
    warnings = {r["ID"] for r in rows if r["Предупреждения качества"]}
    print(f"Камней с проверкой качества {len(tests)}, пар {len(rows)}, с предупреждением {len(warnings)}")
    print(f"Ограничений каталога {len(limited)}, пересечение {len(warnings & limited)}, всего {len(limited | warnings)}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("engine", type=Path)
    parser.add_argument("folder", type=Path)
    parser.add_argument("--workers", type=int, default=2, choices=range(1, 9))
    args = parser.parse_args()
    run(args.engine, args.folder, args.workers)
