"""Проверка условных эффектов на парных сборках из отчёта gems.py."""

import argparse
import csv
import json
import math
from pathlib import Path
import xml.etree.ElementTree as ET

from gems import Client, IGNORE


def with_conditions(doc, inputs):
    config = doc.find(".//ConfigSet")
    for key, value in inputs.items():
        field = config.find(f"Input[@name='{key}']")
        if field is None:
            field = ET.SubElement(config, "Input", name=key)
        if isinstance(value, bool):
            field.set("boolean", str(value).lower())
        else:
            field.set("number", str(value))


def report(client, doc):
    data = client.check(ET.tostring(doc, encoding="unicode"), {})
    issues = [i["code"] for i in data.get("issues", []) if i["code"] not in IGNORE]
    return data["stats"], sorted(issues)


def verify(client, xml, case, skills):
    doc = ET.parse(xml).getroot()
    gem = doc.find(".//Skill").findall("Gem")[-1]
    if not gem.get("gemId").endswith("/SupportGem" + case["gem"]):
        raise ValueError(f"В файле {xml.name} нет ожидаемой поддержки")
    if "skill" in case:
        # При переносе меняются умение и снаряжение. Проверяем ту же поддержку.
        doc = ET.parse(skills[case["skill"]]).getroot()
        doc.find(".//Skill").append(gem)
    with_conditions(doc, case["inputs"])
    gem.set("enabled", "false")
    before, control_issues = report(client, doc)
    gem.set("enabled", "true")
    after, issues = report(client, doc)
    if issues != case.get("issues", []):
        raise ValueError((case["gem"], issues))
    if issues == ["unavailable"]:
        if before != after or control_issues:
            raise ValueError((case["gem"], "Недоступная поддержка повлияла на расчёт", control_issues))
        print(case["gem"], "Поддержка недоступна, показатели совпали")
        return
    key = case["stat"]
    x, y = before.get(key, 0), after[key]
    if not math.isfinite(y) or math.isclose(x, y):
        raise ValueError((case["gem"], key, x, y))
    if "expected" in case and not math.isclose(y, case["expected"], abs_tol=1e-8):
        raise ValueError((case["gem"], key, y, case["expected"]))
    print(case["gem"], key, round(x, 6), round(y, 6))


def run(engine, folder):
    fixture = Path(__file__).resolve().parents[2] / "testdata/native/support-conditions.json"
    cases = json.loads(fixture.read_text(encoding="utf-8"))
    with (folder / "gems.csv").open(encoding="utf-8", newline="") as stream:
        rows = list(csv.DictReader(stream))
        files = {
            row["ID"].split("/SupportGem")[-1]: folder / "xml" / row["XML"]
            for row in rows
            if "/SupportGem" in row["ID"]
        }
    skills = {
        row["ID"].split("/SkillGem")[-1]: folder / "xml" / row["XML"]
        for row in rows if "/SkillGem" in row["ID"]
    }
    client = Client(str(engine.resolve()))
    try:
        for case in cases:
            verify(client, files[case["gem"]], case, skills)
    finally:
        client.p.stdin.close()
        client.p.wait(15)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("engine", type=Path)
    parser.add_argument("folder", type=Path)
    args = parser.parse_args()
    run(args.engine, args.folder)
