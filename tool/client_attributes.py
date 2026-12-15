"""Характеристики активных камней и цвета поддержек из таблиц GGG."""
import argparse
import json
from pathlib import Path

from client_catalog import Table
from client_resources import read


def extract(folder, catalog):
    bases = Table(read(folder, "baseitemtypes.datc64"), 365)
    gems = Table(read(folder, "skillgems.datc64"), 250)
    active = {g["id"] for g in catalog["gems"] if not g["support"]}
    result = {}
    supports = {g["id"] for g in catalog["gems"] if g["support"]}
    colours = {}
    for i in range(gems.count):
        key = bases.text(gems.get(i, 0, "Q"))
        required = [gems.get(i, offset) for offset in (16, 20, 24)]
        if key in supports:
            # Камни без единственной характеристики не окрашиваем по догадке.
            single = [i for i, value in enumerate(required) if value > 0]
            colours[key] = ("Red", "Green", "Blue")[single[0]] if len(single) == 1 else ""
        if key not in active:
            continue
        if sum(required) not in (0, 100):
            raise ValueError(f"Проверьте требования камня {key} {required}")
        result[key] = required
    if set(result) != active:
        raise ValueError("Неполная таблица требований активных камней")
    if set(colours) != supports:
        raise ValueError("Неполная таблица камней поддержки")
    return {"build": str(catalog["build"]), "attributes": result, "supportColours": colours}


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path)
    parser.add_argument("catalog", type=Path)
    parser.add_argument("out", type=Path)
    args = parser.parse_args()
    records = extract(args.folder, json.loads(args.catalog.read_bytes()))
    args.out.write_text(json.dumps(records, sort_keys=True, separators=(",", ":")) + "\n")
