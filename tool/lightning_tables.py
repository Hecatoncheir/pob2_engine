"""Извлечь уровни чар, флаконы и обереги из копии таблиц клиента 27398086.

PYTHONPATH=../pob2_data/tool python3 tool/lightning_tables.py <каталог datc64>
"""
import hashlib
import json
import sys
from pathlib import Path

from client_catalog import Table

SOURCES = {
    "grantedeffects": (298, "e9b5f4c1578d87fc87ef71e62f8e852019db0fb035f24b2adf0e07c9c555ae76"),
    "grantedeffectsperlevel": (120, "9ea7c453f127d1754a27da535b2c582ec8fe2bb88649aa480db01ef77c975c6d"),
    "baseitemtypes": (365, "97c20ec978a1ae67864b4cfa4755a0e60de1d043f2dad906b5f06e966874dee0"),
    "grantedeffectstatsets": (125, "7df4ce24cb46404319920b13c55007b5510ce4dfbe8f682b4b17e89bfa2dd1fc"),
    "grantedeffectstatsetsperlevel": (180, "3ca603a2f2abf2a05bfd75565026f0cfcd7a5f42b77140b66ad6e2d5aa7eca1c"),
    "stats": (106, "6081a3933d128b9f87033231096690cd598701c89b2527a250fae111c7f3975d"),
}
SETS = {
    "ElementalStormLightningPlayer": "storm",
    "LivingLightningZapSpell": "first",
    "LivingLightningZapSpellTwo": "living",
    "TriggeredStaticShocksPlayer": "static",
    "ManaRemnantsPlayer": "mana",
}


def table(path, name):
    width, digest = SOURCES[name]
    raw = (path / (name + ".datc64")).read_bytes()
    if hashlib.sha256(raw).hexdigest() != digest:
        raise ValueError(f"{name} не соответствует снимку 27398086")
    return Table(raw, width)


def extract(path):
    groups = table(path, "grantedeffectstatsets").index()
    levels = table(path, "grantedeffectstatsetsperlevel")
    stats = table(path, "stats")
    base = table(path, "baseitemtypes")
    result = {"flasks": {base.text(i): base.text(i, 32) for i in range(base.count)
                         if base.text(i).startswith("Metadata/Items/Flasks/Four")}}
    effects = table(path, "grantedeffects")
    blink = next(i for i in range(effects.count) if effects.text(i) == "BlinkPlayer")
    cost = table(path, "grantedeffectsperlevel")
    result["blink"] = {cost.get(i, 16): cost.get(i, 28) / 1000 for i in cost.referencing(blink)}
    for name, key in SETS.items():
        rows = {}
        for row in levels.referencing(groups[name]):
            values = dict(zip((stats.text(ref) for ref in levels.array(row, 92)),
                              levels.array(row, 28, numbers=True), strict=True))
            level = levels.get(row, 16)
            values.update(zip((stats.text(ref) for ref in levels.array(row, 124)),
                              levels.array(row, 44, numbers=True), strict=True))
            if key == "mana":
                rows[level] = values["mana_remnants_mana_gain_per_globe"]
            else:
                rows[level] = [values["spell_minimum_base_lightning_damage"],
                               values["spell_maximum_base_lightning_damage"],
                               levels.get(row, 20, "i") / 100]
        result[key] = rows
    if result.pop("first") != result["living"]:
        raise ValueError("Разные диапазоны урона Живой молнии I и II требуют отдельных таблиц")
    return result


if __name__ == "__main__":
    output = Path(__file__).resolve().parents[1] / "internal/domain/clientmeta/lightning.json"
    output.write_text(json.dumps(extract(Path(sys.argv[1])), sort_keys=True) + "\n")
