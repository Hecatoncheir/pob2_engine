"""Сверить привязки строк дерева с исходными таблицами клиента GGG."""

import argparse
import gzip
import json
from pathlib import Path

from client_catalog import ROOT, WIDTH, Table, checked

NATIVE = ROOT.parent / "internal/domain/native"


def table(folder, name):
    path = folder / (name + ".datc64")
    return Table(checked(path.name, path.read_bytes()), WIDTH[name])


def passives(tree):
    yield from tree["nodes"].values()
    for hero in tree["classes"].values():
        yield from hero.get("overrides", {}).values()
        for branch in hero["branches"]:
            yield from branch.get("overrides", {}).values()


def parameters(skills, stats, index):
    values = {}
    # После четырёх основных параметров остальные значения разбросаны
    # по записи. Шестое и седьмое используются в Way of the Mountain.
    offsets = (32, 36, 40, 44, 125, 403, 407)
    keys = skills.array(index, 16)
    if len(keys) > len(offsets):
        raise ValueError(f"Изменилась структура PassiveSkills в строке {index}")
    for key, offset in zip(keys, offsets):
        values[stats.text(key)] = skills.get(index, offset, "i")
    return values


def verify(skills, stats):
    with gzip.open(NATIVE / "tree.json.gz") as source:
        nodes = {p["id"]: p for p in passives(json.load(source))}
    with gzip.open(NATIVE / "oracle.json.gz") as source:
        nodes.update((p["id"], p) for p in json.load(source).values())
    rows = json.loads((NATIVE / "passive_stats.json").read_text())
    indexes = skills.index()
    seen = set()
    for row in rows:
        key, line = row["node"], row["line"]
        if (key, line) in seen or line not in nodes[key]["lines"]:
            raise ValueError(f"Повтор или расхождение с деревом {key} {line}")
        seen.add((key, line))
        client = parameters(skills, stats, indexes[key])
        if not row["stats"] or not row["stats"].items() <= client.items():
            raise ValueError(f"Расхождение с клиентом {key} {line} {client}")
    print(f"Проверено {len(rows)} строк в {len(set(k for k, _ in seen))} узлах")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path, help="Папка таблиц Steam 27615557")
    folder = parser.parse_args().folder
    verify(table(folder, "passiveskills"), table(folder, "stats"))
