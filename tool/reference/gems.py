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

ROOT = Path(__file__).resolve().parents[2]
WEAPONS = {
    "staff": "Wrapped Quarterstaff",
    "mace": "Wooden Club",
    "bow": "Shortbow",
    "axe": "Dull Hatchet",
    "crossbow": "Makeshift Crossbow",
    "dagger": "Skinning Knife",
    "sword": "Vampiric Longsword",
}
IGNORE = {"estimate", "info", "calculated"}
BASE = ROOT / "testdata/native/sessions/fireball.xml"


def read_catalog(path):
    gems = json.loads(path.read_bytes())["gems"]
    rows = {g["id"]: g for g in gems}
    if (
        len(rows) != 1492
        or len(gems) != len(rows)
        or sum(g["support"] for g in gems) != 737
    ):
        raise ValueError("Нужен снимок клиента 27353744 без повторов")
    with path.open("rb") as f:
        profiles = json.loads(
            subprocess.check_output(
                ["go", "run", "./tool/gemmatrix"], cwd=ROOT, stdin=f
            )
        )
    if profiles.keys() != rows.keys():
        raise ValueError("Идентификаторы матрицы и каталога расходятся")
    return rows, profiles


def equip(doc, weapon):
    items = doc.find("Items")
    gear = {
        "Helmet": "Rarity: RARE\nTest\nShabby Hood\n--------\n+150 to Strength\n+150 to Dexterity\n+150 to Intelligence\n+150 to maximum Mana"
    }
    if weapon in WEAPONS:
        gear["Weapon 1"] = WEAPONS[weapon]
    if weapon == "shield":
        gear.update({"Weapon 1": "Wooden Club", "Weapon 2": "Splintered Tower Shield"})
    for i, (slot, raw) in enumerate(gear.items(), 1):
        ET.SubElement(items, "Item", id=str(i)).text = raw
        ET.SubElement(items.find("ItemSet"), "Slot", name=slot, itemId=str(i))


def add(group, g):
    key = g["id"]
    level = min(g["levels"], key=lambda x: abs(x - 10))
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


def build(main, profile, support=None):
    doc = ET.parse(BASE)
    doc.find("Build").set("level", "90")
    skill = doc.find(".//Skill")
    skill.remove(skill.find("Gem"))
    skill.set("includeInFullDPS", "true")
    add(skill, main)
    if support:
        add(skill, support)
    equip(doc, profile.get("weapon"))
    for name, val in {
        "enemyLevel": 70,
        "campaignSpirit": 100,
        "rotationSeconds": 10,
    }.items():
        ET.SubElement(doc.find(".//ConfigSet"), "Input", name=name, number=str(val))
    return ET.tostring(doc.getroot(), encoding="unicode")


def check(client, xml):
    r = client.check(xml, {})
    if r["groups"] != 1 or any(not math.isfinite(x) for x in r["stats"].values()):
        raise ValueError("Ожидалась одна группа с конечными показателями")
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


def best(options, results):
    def rank(key):
        stats, issues = results[key]
        return (
            bool(issues),
            stats.get("FullDPS", 0) <= 0,
            not key.endswith(("SkillGemFireball", "SkillGemPerforate", "SkillGemArc")),
            key,
        )

    return min(options, key=rank)


def summary(stats, old, issues, support, matched):
    if not matched:
        return "нет подходящей группы"
    if issues:
        return "есть ограничения"
    if not support:
        return (
            "есть урон" if stats.get("FullDPS", 0) > 0 else "нет прямой проверки урона"
        )
    if old.get("FullDPS", 0) != stats.get("FullDPS", 0):
        return "изменился FullDPS"
    if stats != old:
        return "изменились другие показатели"
    return "нет изменения"


def report(out, rows, profiles, targets, results):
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
            old = results[main][0] if g["support"] else {}
            eligible = profiles[key].get("eligible", [])
            state = summary(
                stats, old, issues, g["support"], not g["support"] or bool(eligible)
            )
            counts[state] += 1
            changed = (
                sorted(
                    k for k in stats.keys() | old.keys() if stats.get(k) != old.get(k)
                )
                if old
                else []
            )
            details[key] = {
                "main": main,
                "stats": stats,
                "issues": issues,
                "state": state,
            }
            writer.writerow(
                [
                    f"{i:04}.xml",
                    key,
                    g["ru"] or g["name"],
                    "поддержка" if g["support"] else "умение",
                    main,
                    len(eligible) if g["support"] else "",
                    state,
                    old.get("FullDPS", ""),
                    stats.get("FullDPS", 0),
                    " ".join(changed),
                    " ".join(sorted({x["code"] for x in issues})),
                    " | ".join(x["message"] for x in issues),
                ]
            )
    (out / "details.json").write_text(
        json.dumps(details, ensure_ascii=False, allow_nan=False), encoding="utf-8"
    )
    print(json.dumps(counts, ensure_ascii=False, indent=2))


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
        main = best(profiles[key].get("eligible", list(results)), results)
        targets[key] = main
        cases.append((i, key, build(rows[main], profiles[main], g)))
    results.update(run(args, cases))
    report(args.out, rows, profiles, targets, results)


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    for name in ["engine", "catalog", "out"]:
        p.add_argument(name, type=Path)
    p.add_argument("--workers", type=int, default=6, choices=range(1, 25))
    audit(p.parse_args())
