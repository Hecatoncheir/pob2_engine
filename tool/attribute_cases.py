"""Запоминает пути и независимые эталонные прибавки из числовых полей GGG."""
import argparse
import gzip
import json
from collections import deque
from pathlib import Path

from client_catalog import ROOT, checked


def routes(tree):
    pending = deque((hero, [value["start"]]) for hero, value in sorted(tree["classes"].items()))
    seen = set()
    while pending:
        hero, path = pending.popleft()
        key = path[-1]
        if key in seen:
            continue
        seen.add(key)
        yield hero, path
        pending.extend((hero, path + [node]) for node in tree["nodes"][str(key)]["edges"] if node not in seen)


def cases(source, tree):
    variants = {v["id"]: v for v in source["skillOverrides"].values() if v.get("id")}
    for hero, path in routes(tree):
        pos = str(path[-1])
        override = tree["classes"][hero]["overrides"].get(pos)
        raw = variants[override["id"]] if override else source["nodes"][pos]
        expected = [raw.get("granted" + name, 0) for name in ("Strength", "Dexterity", "Intelligence")]
        if any(expected):
            yield dict(hero=hero, path=path, expected=expected)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("tree", type=Path)
    args = parser.parse_args()
    source = json.loads(checked("ggg.json", args.tree.read_bytes()))
    with gzip.open(ROOT.parent / "internal/domain/native/tree.json.gz") as file:
        entries = list(cases(source, json.load(file)))
    target = ROOT.parent / "testdata/native/attributes.json"
    target.write_text("[\n" + ",\n".join(json.dumps(row) for row in entries) + "\n]\n")
    print("Контрольных путей", len(entries))
