"""Проверка расчётов по контрольным числам и границ расхождений с PoB."""

import argparse
import csv
import math
import xml.etree.ElementTree as ET
from pathlib import Path

from audit import Client
from gems import add, build, read_catalog

ROOT = Path(__file__).parent
ORB = "Metadata/Items/Gems/SkillGemOrbOfStorms"


def expectations():
    # Радиус и длительность Сферы бурь в снимке 27491293. Каждую поддержку
    # проверяем отдельно, чтобы побочный эффект не компенсировал ошибку.
    yield None, 56, 12, 1
    yield "MagnifiedEffect", 56 * math.sqrt(1.35), 12, 1
    yield "MagnifiedEffectTwo", 56 * math.sqrt(1.45), 12, 1
    yield "Overabundance", 56, 6, 2
    yield "OverabundanceTwo", 56, 7.2, 2
    yield "Persistence", 56, 15.6, 1
    yield "FastForward", 56, 8.4, 1


def action_numbers():
    # Уровень 10 без качества. База и добавочный радиус взяты
    # из разных столбцов GrantedEffectStatSetsPerLevel.
    yield "FrostBomb", {"SkillRadius": 24 + 3, "Cooldown": 6}
    yield "LightningSpear", {"AttackDamagePct": 211, "BaseManaCost": 19}
    yield "LeapSlam", {"AttackDamagePct": 226, "BaseManaCost": 41}
    yield "StormWave", {"AttackDamagePct": 211, "BaseManaCost": 23}
    yield "VipersBite", {"AttackDamagePct": 191, "BaseManaCost": 27}
    yield "Hypothermia", {"HypothermiaPlayerMagnitude": 26, "HypothermiaPlayerDuration": 6.6}


def numbers(args):
    rows, profiles = read_catalog(args.catalog)
    client = Client(str(args.engine))
    try:
        for index, (name, radius, duration, limit) in enumerate(expectations(), 1):
            support = None
            if name:
                key = next(k for k in rows if k.endswith("/SupportGem" + name))
                if ORB not in profiles[key].get("eligible", []):
                    raise ValueError(f"Недоступная пара {key}")
                support = rows[key]
            expected = {
                "SkillRadius": radius,
                "Duration": duration,
                "OrbLimit": limit,
                "SkillEffectSeconds": duration,
            }
            # Здесь у всех поддержек один и тот же источник. Пары каталога
            # собираются отдельно, например FastForward с FrostBomb.
            doc = ET.fromstring(build(rows[ORB], profiles[ORB]))
            if support:
                add(doc.find(".//Skill"), support)
            result = client.check(ET.tostring(doc, encoding="unicode"), expected)
            if result["differences"] or result["matched"] != len(expected):
                raise ValueError((name, result["differences"]))
        count = index * len(expected)
        for skill, expected in action_numbers():
            key = next(k for k in rows if k.endswith("/SkillGem" + skill))
            result = client.check(build(rows[key], profiles[key]), expected)
            if result["differences"] or result["matched"] != len(expected):
                raise ValueError((skill, result["differences"]))
            count += len(expected)
        print(f"Проверено через MCP {count} значений")
    finally:
        client.p.stdin.close()
        client.p.wait(15)


def differences(path):
    with path.open(encoding="utf-8", newline="") as stream:
        rows = list(csv.reader(stream))[1:]
    result = {(r[0], r[1]): r[2:] for r in rows}
    if len(result) != len(rows):
        raise ValueError(f"Повтор строки в {path}")
    return result


def compare(folder, name):
    known = differences(ROOT / f"differences-{name}.csv")
    current = differences(folder / "differences.csv")
    if len(list(folder.glob("*.json"))) != 540:
        raise ValueError(f"Неполная выборка в {folder}")
    new = {k for k, v in current.items() if known.get(k) != v}
    if new:
        raise ValueError(f"Новые или изменённые расхождения {sorted(new)}")
    print(name, "осталось", len(current), "устранено", len(known) - len(current))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("engine", type=Path)
    parser.add_argument("catalog", type=Path)
    parser.add_argument("--standard", type=Path)
    parser.add_argument("--explicit", type=Path)
    args = parser.parse_args()
    numbers(args)
    for name in ("standard", "explicit"):
        if folder := getattr(args, name):
            compare(folder, name)
