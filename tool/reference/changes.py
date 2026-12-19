"""Различия двух отчётов MCP по идентификатору камня независимо от порядка строк."""
import argparse
import csv
import math
from pathlib import Path


def read(path):
    values = {}
    with path.open(encoding="utf-8-sig") as source:
        for row in csv.DictReader(source):
            name = row["ID"]
            if not name or name in values:
                raise ValueError(f"{path} — пропущен или повторяется ID {name}")
            value = row["FullDPS"]
            if value and not math.isfinite(float(value)):
                raise ValueError(f"{path} — неверный урон {name}")
            values[name] = row
    if not values:
        raise ValueError(f"{path} — нет данных")
    return values


def compare(before, after):
    for key in sorted(before.keys() | after.keys()):
        a, b = before.get(key, {}), after.get(key, {})
        x, y = a.get("FullDPS", ""), b.get("FullDPS", "")
        if x == y and all(a.get(k) == b.get(k) for k in ("Результат", "Сообщения", "Умение")):
            continue
        yield [key, a.get("Результат", ""), b.get("Результат", ""), x, y,
               a.get("Сообщения", ""), b.get("Сообщения", "")]


def report(previous, current, out, engine=None):
    before, after = read(previous), read(current)
    rows = list(compare(before, after))
    with out.open("w", newline="", encoding="utf-8-sig") as f:
        writer = csv.writer(f)
        writer.writerow(["ID", "Было", "Стало", "FullDPS до", "FullDPS после", "Сообщения до", "Сообщения после"])
        writer.writerows(rows)
    lost = [key for key, _, _, x, y, *_ in rows if float(x or 0) > 0 and float(y or 0) <= 0]
    print(f"Изменено строк {len(rows)}, исчез положительный FullDPS у {len(lost)}")
    if engine and lost:
        from recheck_damage import recheck
        lost = list(recheck(engine, current.parent, before, after, lost))
    if lost:
        raise ValueError("Проверьте исчезновение урона у " + ", ".join(lost))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    for key in ("previous", "current", "out"):
        parser.add_argument(key, type=Path)
    parser.add_argument("--engine", type=Path, help="Движок для повторной проверки случаев исчезновения урона через MCP")
    report(**vars(parser.parse_args()))
