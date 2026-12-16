"""Получить стоимость поддержания атак из таблиц GGG 27398086."""
import hashlib
import json
import re
import sys
from pathlib import Path

from client_catalog import Table
from lightning_tables import table

COSTS = "a69ce9b7de98a20024093834222ee11d4587c99bb205eae4078f0ebdd9bad044"
KEYWORDS = "31cbb2da6f99361d593bdc6eb4946fad7979464c61244e0e5124a65eca3fd0ba"


def checked(path, name, digest):
    data = (path / (name + ".datc64")).read_bytes()
    if hashlib.sha256(data).hexdigest() != digest:
        raise ValueError(f"{name} не соответствует снимку 27398086")
    return data


def perfection(path):
    text = checked(path, "keywordpopups", KEYWORDS).decode("utf-16le", errors="ignore")
    pattern = r"Perfection lasts for (\d+) seconds and can stack up to (\d+) times, granting (\d+)% more Damage per stack"
    found = re.findall(pattern, text)
    if len(found) != 1:
        raise ValueError("Изменились условия накопления совершенства")
    return dict(zip(["seconds", "limit", "more"], map(int, found[0]), strict=True))


def scales(path):
    kinds = Table(checked(path, "costtypes", COSTS), 37)
    effects = table(path, "grantedeffects")
    levels = table(path, "grantedeffectsperlevel")
    result = {}
    for i in range(levels.count):
        row = levels.get(i, 0)
        key = effects.text(row)
        if not key.endswith("Player"):
            continue
        types = [kinds.text(k) for k in effects.array(row, 209)]
        if types not in (["ManaPerMinute"], ["LifePerMinute"], ["Life"]):
            continue
        raw = levels.array(i, 92, numbers=True)
        if len(raw) != 1:
            raise ValueError(f"Изменилась схема затрат {key}")
        out = result.setdefault(key, {"type": types[0], "levels": {}})
        out["levels"][levels.get(i, 16)] = raw[0]
    return result


if __name__ == "__main__":
    folder = Path(sys.argv[1])
    print(json.dumps({"client": "27398086", "perfection": perfection(folder),
                      "costs": scales(folder)}, sort_keys=True, separators=(",", ":")))
