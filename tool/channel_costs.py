"""Получить стоимость поддержания атак из таблиц GGG 27491293."""
import hashlib
import json
import re
import sys
from pathlib import Path

from client_catalog import Table
from lightning_tables import table

COSTS = "a69ce9b7de98a20024093834222ee11d4587c99bb205eae4078f0ebdd9bad044"
KEYWORDS = "37a4916835214a09dbbec4568c62bdbfc367a571ce0520b9461a1e126ea29f2c"
CHARACTER = "00b034ffba1097335eaa0ee370c0aeec4b2f7acea91f8c55ab313788dc30a40b"


def checked(path, name, digest):
    data = (path / (name + ".datc64")).read_bytes()
    if hashlib.sha256(data).hexdigest() != digest:
        raise ValueError(f"{name} не соответствует снимку 27491293")
    return data


def perfection(path):
    text = checked(path, "keywordpopups", KEYWORDS).decode("utf-16le", errors="ignore")
    pattern = r"Perfection lasts for (\d+) seconds and can stack up to (\d+) times, granting (\d+)% more Damage per stack"
    found = re.findall(pattern, text)
    if len(found) != 1:
        raise ValueError("Изменились условия накопления совершенства")
    return dict(zip(["seconds", "limit", "more"], map(int, found[0]), strict=True))


def player_stun_duration(path):
    raw = (path / "character.ot").read_bytes()
    if hashlib.sha256(raw).hexdigest() != CHARACTER:
        raise ValueError("character.ot не соответствует снимку 27491293")
    values = re.findall(r"(?m)^\s*base_heavy_stun_duration_ms = (\d+)\s*$", raw.decode("utf-16"))
    if len(values) != 1 or int(values[0]) <= 0:
        raise ValueError("Не определена длительность тяжёлого оглушения персонажа")
    return int(values[0])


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
    print(json.dumps({"client": "27491293", "perfection": perfection(folder),
                      "playerStunDurationMS": player_stun_duration(folder),
                      "costs": scales(folder)}, sort_keys=True, separators=(",", ":")))
