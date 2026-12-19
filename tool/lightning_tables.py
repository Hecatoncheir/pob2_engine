"""Извлечь уровни чар, флаконы и обереги из копии таблиц клиента 27491293.

PYTHONPATH=../pob2_data/tool python3 tool/lightning_tables.py <каталог datc64>
"""
import hashlib
import json
import sys
from pathlib import Path

from client_catalog import Table

SOURCES = {
    "grantedeffects": (298, "52e21159f520c95c43254bb711b2c531daebd048b6b388120517ff6c8640ad3f"),
    "grantedeffectsperlevel": (120, "7c1c8dcf2add4206b4fb27dcc5492cde367e642a048ab64f83386e5f255f2930"),
    "baseitemtypes": (365, "337b191557a8be6e67de7689d766a6f716d82329bf0657d50fda2b6e37c299e2"),
    "grantedeffectstatsets": (125, "eef245d0f393ed4f9c7e1881923f7d670f1f8b477c11a728ca94e0c8c2abca29"),
    "grantedeffectstatsetsperlevel": (180, "78ed5d623ec682e0c8fe3c604762aa725812ba89a853b18852eaadc030b9a395"),
    "stats": (106, "2b4fa19b6a51eb1f2d4611fb33e295c07810be9a64fe1a1edd211cd0b5705091"),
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
        raise ValueError(f"{name} не соответствует снимку 27491293")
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
