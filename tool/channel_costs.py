"""Получить стоимость поддержания атак из таблиц GGG 27615557."""
import hashlib
import json
import re
import sys
from pathlib import Path

from client_catalog import Table
from lightning_tables import table

COSTS = "cd5aa7324e6a1419e2199d9b30d33272a698b4df485c8d8db7e6fa169e617f3f"
KEYWORDS = "376c0b9d12d2e8d7a74ab50f4f86c2d4348d58b21be4294ab5f0e765f69864d0"
CHARACTER = "22d71cbc829ae27ae11676116b26cb380a63b600e542dfb83df27ded3aa7f2cc"


def checked(path, name, digest):
    data = (path / (name + ".datc64")).read_bytes()
    if hashlib.sha256(data).hexdigest() != digest:
        raise ValueError(f"{name} не соответствует снимку 27615557")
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
        raise ValueError("character.ot не соответствует снимку 27615557")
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
    print(json.dumps({"client": "27615557", "perfection": perfection(folder),
                      "playerStunDurationMS": player_stun_duration(folder),
                      "costs": scales(folder)}, sort_keys=True, separators=(",", ":")))
