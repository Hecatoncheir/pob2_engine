"""Длительность и стоимость каждого действия в цепочке из снимка клиента."""

import argparse
import json
import sys
from pathlib import Path

META = Path(__file__).resolve().parents[2] / "internal/domain/clientmeta"


def action_id(action):
    return action["id"]


def effects_in(graph):
    # У этих самостоятельных действий нет обычной таблицы урона и времени чар.
    yield from ("WitherPlayer", "SnipersMarkPlayer", "BarragePlayer", "VolatileDeadPlayer",
                "SigilOfPowerPlayer", "SacredGroundPlayer", "BoneOfferingPlayer")
    for chains in graph.values():
        for chain in chains:
            if chain.get("linked") and not chain.get("unused"):
                yield chain["root"]["id"]
                yield from map(action_id, chain["linked"])


def read_effects(table, names):
    effects = table("grantedeffects", 298)
    costs = table("costtypes", 37)
    result = {}
    for i in range(effects.count):
        key = effects.text(i)
        if key in names:
            kinds = [costs.text(row) for row in effects.array(i, 209)]
            result[i] = dict(id=key, cast=effects.get(i, 76, "i"), costs=kinds, levels={})
    if len(result) != len(names):
        raise ValueError("Не все действия есть в снимке")
    return result


def add_levels(rows, result):
    for i in range(rows.count):
        entry = result.get(rows.get(i, 0))
        if entry is None:
            continue
        level = rows.get(i, 16)
        timing = [rows.get(i, col, "i") for col in (80, 56, 116)]
        amounts = rows.array(i, 92, numbers=True)
        if len(amounts) != len(entry["costs"]):
            raise ValueError((entry["id"], level, amounts))
        if any(timing) or any(amounts):
            entry["levels"][level] = timing + amounts


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("tools", type=Path)
    parser.add_argument("tables", type=Path)
    args = parser.parse_args()
    sys.path.insert(0, str(args.tools.resolve()))
    from client_catalog import Table
    from pins import read

    def table(name, width):
        return Table(read(args.tables, name + ".datc64"), width)

    graph = json.loads((META / "actions.json").read_text())
    entries = read_effects(table, set(effects_in(graph["actions"])))
    add_levels(table("grantedeffectsperlevel", 120), entries)
    times = {item.pop("id"): item for item in entries.values()}
    data = dict(build=graph["build"], times=times)
    (META / "chain_times.json").write_text(json.dumps(data, sort_keys=True, separators=(",", ":")) + "\n")


if __name__ == "__main__":
    main()
