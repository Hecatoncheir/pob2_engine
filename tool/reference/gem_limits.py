"""Разделить ограничения снимка и расчёта, повторить сценарии с недостающими условиями через MCP."""

import argparse
import csv
import json
from collections import Counter
from pathlib import Path
import xml.etree.ElementTree as ET

from chain_cases import grant_ward
from gems import Client, ROOT
from support_scenarios import report, with_conditions

CONDUCTIVE_RUNES = {"SkillGemConductiveRunes", "SkillGemAscendancyConductiveRunes"}


def reason(row, actions):
    group = actions[row["ID"]]
    if not group:
        raise ValueError(f"Нет действия для {row['ID']}")
    if all(action.get("unused") for action in group):
        return "не используется в снимке"
    if all(action["root"]["id"] == "DoLiterallyNothingPlayer" for action in group):
        return "заглушка"
    if row["Коды"] == "missing":
        return "нужны условия"
    return "неполный расчёт"


def settings(gem):
    if gem in {"SupportGemIceBite", "SupportGemIceBiteTwo"}:
        return {"freezeThreshold": 100}
    if gem in {
        "SupportGemPracticalMagic", "SupportGemPracticalMagicTwo",
        "SupportGemDevastate", "SupportGemOverpoweringFury",
    }:
        return {"enemyHeavyStunThreshold": 100}
    if gem == "SupportGemAutoReload":
        return {"enemyHeavyStunThreshold": 1}
    if gem == "SupportGemCombatReload":
        return {"reloadRollSeconds": 0.4}
    if gem == "SkillGemAscendancyDartTraps":
        return {"ascendancyTrials": 1}
    if gem == "SupportGemAccelerationTwo":
        return {"enemyDistance": 10}
    if gem.startswith("SupportGemInevitableCritical"):
        return {"critWaitSeconds": 8}
    if gem.startswith("SupportGemBurgeon"):
        return {"supportChannelSeconds": 3}
    if gem in {
        "SupportGemEnragedWarcry", "SupportGemEnragedWarcryTwo", "SupportGemRagingCry",
        "SupportGemRageforged", "SupportGemRageforgedTwo", "SupportGemGrudge",
        "SkillGemBerserk", "SkillGemEternalRage",
    }:
        return {"currentRage": 30}
    return {}


def manual_thresholds(config, doc, stats, inputs):
    ET.SubElement(config, "Input", name="thresholdMode", string="manual")
    for key, name in (
        ("enemyAilmentThreshold", "EstimatedAilmentThreshold"),
        ("electrocutionThreshold", "EstimatedElectrocutionThreshold"),
        ("freezeThreshold", "EstimatedFreezeThreshold"),
        ("enemyHeavyStunThreshold", "EstimatedHeavyStunThreshold"),
    ):
        if key not in inputs:
            with_conditions(doc, {key: stats[name]})


def check_defaults(client, gem, doc):
    stats, issues = report(client, doc)
    if issues:
        raise ValueError((gem, "базовые условия", issues))
    config = doc.find(".//ConfigSet")
    if any(key.endswith("Threshold") for key in settings(gem)):
        manual_thresholds(config, doc, stats, settings(gem))
    else:
        ET.SubElement(config, "Input", name="battleScenario", string="custom")


def check_scenario(client, gem, files):
    doc = ET.parse(files[gem]).getroot()
    darts = gem == "SkillGemAscendancyDartTraps"
    if darts:
        # В старых отчётах присутствовали только дротики.
        skill_set = doc.find(".//SkillSet")
        if len(skill_set) > 1:
            skill_set.remove(skill_set[1])
    else:
        check_defaults(client, gem, doc)
    _, issues = report(client, doc)
    if set(issues) != {"missing"}:
        raise ValueError((gem, issues))
    with_conditions(doc, settings(gem))
    if darts:
        trap = ET.parse(files["SkillGemConcussiveTrap"])
        doc.find("Build").attrib.update(className="Shadow", ascendClassName="Infiltrator")
        doc.find("Tree/Spec").attrib.update(
            classId="4", ascendClassId="2", nodes="44683,45406,56451,38263"
        )
        doc.find(".//SkillSet").append(trap.find(".//Skill"))
        doc.remove(doc.find("Items"))
        doc.append(trap.find("Items"))
    stats, issues = report(client, doc)
    if issues:
        raise ValueError((gem, issues))
    if darts:
        check_darts(stats)
    print(gem, settings(gem), stats.get("FullDPS", 0))


def check_darts(stats):
    if stats.get("DamagePerAttempt", 0) <= 0:
        raise ValueError("Не рассчитан урон за одно срабатывание дротиков")
    if stats.get("DartTriggers") != 4:
        raise ValueError(f"Ожидалось четыре срабатывания дротиков, получено {stats.get('DartTriggers')}")


def classify(row, actions, totals):
    if row["Результат"] != "есть ограничения":
        return
    category = reason(row, actions)
    totals[category] += 1
    gem = row["ID"].split("/")[-1]
    if category == "нужны условия" and not settings(gem) and gem not in CONDUCTIVE_RUNES:
        raise ValueError(f"Не заданы условия для {row['ID']}")


def check_conductive_runes(client, gem, path):
    doc = ET.parse(path).getroot()
    _, issues = report(client, doc)
    if issues != ["missing"]:
        raise ValueError((gem, issues))
    grant_ward(doc)
    stats, issues = report(client, doc)
    if issues or stats.get("ConductiveRunesActivated", 0) <= 0 or stats.get("FullDPS", 0) <= 0:
        raise ValueError((gem, issues, stats))
    print(gem, "с рунической защитой", stats["FullDPS"])


def run(engine, folder):
    actions = json.loads((ROOT / "internal/domain/clientmeta/actions.json").read_bytes())["actions"]
    with (folder / "gems.csv").open(encoding="utf-8", newline="") as stream:
        rows = list(csv.DictReader(stream))
    files = {row["ID"].split("/")[-1]: folder / "xml" / row["XML"] for row in rows}
    if len(files) != len(rows) or not rows:
        raise ValueError("Нужен отчёт по камням без повторов")
    totals = Counter()
    client = Client(str(engine.resolve()))
    try:
        for row in rows:
            gem = row["ID"].split("/")[-1]
            classify(row, actions, totals)
            if settings(gem):
                check_scenario(client, gem, files)
            if gem in CONDUCTIVE_RUNES:
                check_conductive_runes(client, gem, files[gem])
    finally:
        client.p.stdin.close()
        client.p.wait(15)
    print(json.dumps(totals, ensure_ascii=False, sort_keys=True))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("engine", type=Path)
    parser.add_argument("folder", type=Path)
    args = parser.parse_args()
    run(args.engine, args.folder)
