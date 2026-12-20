"""Парные проверки звериных форм на одном и том же талисмане через MCP."""

import argparse
import csv
import xml.etree.ElementTree as ET
from pathlib import Path

from gems import Client, FORM_CASES, check
from support_scenarios import with_conditions


# Внутри каждой пары меняется только перечисленное условие.
CASES = {
    "MoltenCrash": ({"moltenCrashDistance": 3}, {"moltenCrashDistance": 0}, "Group1Strikes", 10, 12),
    "BearMaul": ({"rotationSeconds": 1.2}, {"quality": 20}, "RotationRageRemaining", 5, 7),
    "FuriousSlam": ({"currentRage": 9, "rotationSeconds": 2}, {"currentRage": 10}, "Group1EnhancedStrikes", 0, 1),
    "LunarAssault": ({}, {"quality": 20}, "LunarColdPct", 0, 20),
    "Rend": ({"powerCharges": 0}, {"powerCharges": 1}, "PowerChargesSpent", 0, 1),
    "WolfCrossSlash": ({"enemyMarked": False}, {"enemyMarked": True}, "Group1Followups", 5, 6),
    "WingBlast": ({"enemyPrimedForStun": False}, {"enemyPrimedForStun": True}, "PowerChargesGained", 0, 1),
    "RollingMagma": ({"hitsPerUse": 1.5}, {"hitsPerUse": 100}, "Group1Followups", 6, 48),
}


def evaluate(client, xml, settings):
    root = ET.fromstring(xml)
    opts = settings.copy()
    root.find(".//Gem").set("quality", str(opts.pop("quality", 0)))
    with_conditions(root, opts)
    stats, issues = check(client, ET.tostring(root, encoding="unicode"))
    if issues or stats.get("FullDPS", 0) <= 0:
        raise ValueError(f"Нет урона или остались ограничения {issues}")
    return stats


def verify(client, xml, key):
    before, changes, metric, low, high = CASES[key]
    base = evaluate(client, xml, before)
    active = evaluate(client, xml, {**before, **changes})
    values = base.get(metric, 0), active.get(metric, 0)
    if values != (low, high):
        raise ValueError(f"{key} — {metric} {values}, ожидалось {(low, high)}")
    if key != "BearMaul" and active["FullDPS"] <= base["FullDPS"]:
        raise ValueError(f"{key} — дополнительный урон не вошёл в ротацию")
    if key == "BearMaul" and active["FullDPS"] != base["FullDPS"]:
        raise ValueError("Свирепость от удара не должна усиливать сам удар")
    weapon = "Rarity: UNIQUE\nFury of the King\nAshbark Talisman" if key == "MoltenCrash" else "Changeling Talisman"
    wrong = xml.replace(weapon, "Wooden Club")
    disabled, issues = check(client, wrong)
    if disabled.get("FullDPS", 0) or not any("талисман" in i["message"] for i in issues):
        raise ValueError(f"{key} — не распознано неверное оружие")
    print(key, metric, *values, sep="\t")


def rotation(client, files, source, receiver, **options):
    doc = ET.fromstring(files[source])
    doc.find(".//Gem").set("quality", str(options.pop("quality", 0)))
    doc.find(".//SkillSet").append(ET.fromstring(files[receiver]).find(".//Skill"))
    with_conditions(doc, dict(rotationSeconds=30, **options))
    result = client.check(ET.tostring(doc, encoding="unicode"), {})
    stats = result["stats"]
    if result["groups"] != 2 or not stats.get("Group2DPS") or stats.get("Group2FormChanges") != 0:
        raise ValueError(f"{source} и {receiver} — нарушено чередование в одной форме")
    return stats


def shared_resources(client, files):
    for quality in (0, 20):
        s = rotation(client, files, "BearMaul", "FuriousSlam", quality=quality)
        gained = s["Group1Uses"] * (5 + quality / 10)
        spent = 10 * s.get("Group2EnhancedStrikes", 0)
        if not spent or spent != s["RotationRageSpent"] or gained != spent + s["RotationRageRemaining"]:
            raise ValueError("Нарушен баланс свирепости между группами")
        print("BearMaul+FuriousSlam", quality, gained, spent, sep="\t")
    for ready in (False, True):
        s = rotation(client, files, "WingBlast", "Rend", enemyPrimedForStun=ready)
        if bool(s["PowerChargesGained"]) != ready or bool(s["PowerChargesSpent"]) != ready:
            raise ValueError("Нарушен обмен зарядами энергии между группами")
        if bool(s["Group2EnhancedStrikes"]) != ready:
            raise ValueError("Второе умение не учитывает полученные заряды")
        print("WingBlast+Rend", ready, s["PowerChargesSpent"], s["Group2EnhancedStrikes"], sep="\t")


def run(engine, folder):
    with (folder / "gems.csv").open(encoding="utf-8") as src:
        files = {r["ID"].split("/SkillGem")[-1]: r["XML"] for r in csv.DictReader(src)}
    if CASES.keys() != FORM_CASES.keys():
        raise ValueError("Не все сценарии звериных форм имеют парную проверку")
    client = Client(str(engine.resolve()))
    try:
        inputs = {k: (folder / "xml" / files[k]).read_text(encoding="utf-8") for k in CASES}
        for key, xml in inputs.items():
            verify(client, xml, key)
        shared_resources(client, inputs)
    finally:
        client.p.stdin.close()
        client.p.wait(15)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("engine", type=Path)
    parser.add_argument("folder", type=Path)
    options = parser.parse_args()
    run(options.engine, options.folder)
