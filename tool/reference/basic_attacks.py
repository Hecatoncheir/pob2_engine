"""Проверка обычных атак и сумм журнала через MCP на документах gems.py."""

import argparse
import csv
import json
from math import isclose
from pathlib import Path

from gems import Client, ROOT


def check_interval(name, total, parts):
    if any(v < 0 for v in parts.values()) or not isclose(total, sum(parts.values()), abs_tol=1e-7):
        raise ValueError((name, total, parts))


def validate_log(name, log, stats, seconds):
    values = log["damage"]
    if log.get("trial") or log["seconds"] != seconds or not values:
        raise ValueError(f"{name} — неполный или случайный журнал")
    for total, parts in zip(values, log["damageByType"], strict=True):
        check_interval(name, total, parts)
    dps = stats["FullDPS"]
    if dps <= 0 or not isclose(dps * seconds, sum(values), abs_tol=1e-6):
        raise ValueError((name, dps, sum(values)))


def check(client, name, path, case):
    client.call("tools/call", {"name": "pob_import_xml", "arguments": {"xml": path.read_text(encoding="utf-8")}})
    data = client.call("tools/call", {"name": "pob_check_build", "arguments": {}})
    result = data["structuredContent"]["result"]["report"]
    if result["clientBuild"] != case["clientBuild"] or result.get("warnings"):
        raise ValueError((name, result["clientBuild"], result.get("warnings")))
    stats = result["stats"]
    uses = case["uses"][name]
    expected = {"Group1Uses": uses, **case["expected"].get(name, {})}
    if name in case["paired"]:
        expected.update(Group1MainHandHits=(uses + 1) // 2, Group1OffHandHits=uses // 2)
    for key, value in expected.items():
        if stats.get(key) != value:
            raise ValueError((name, key, stats.get(key), value))
    validate_log(name, result["combatLog"], stats, case["seconds"])
    print(name, uses, round(stats["FullDPS"], 6))


def run(engine, folder):
    fixture = ROOT / "testdata/native/basic-attacks.json"
    case = json.loads(fixture.read_text(encoding="utf-8"))
    prefix = "SkillGemPlayerDefault"
    with (folder / "gems.csv").open(encoding="utf-8", newline="") as stream:
        files = {row["ID"].split(prefix)[-1]: folder / "xml" / row["XML"]
                 for row in csv.DictReader(stream) if prefix in row["ID"]}
    if files.keys() != case["uses"].keys():
        raise ValueError("Изменился состав обычных атак")
    client = Client(str(engine.resolve()))
    try:
        for name, path in files.items():
            check(client, name, path, case)
    finally:
        client.p.stdin.close()
        client.p.wait(15)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("engine", type=Path)
    parser.add_argument("folder", type=Path)
    args = parser.parse_args()
    run(args.engine, args.folder)
