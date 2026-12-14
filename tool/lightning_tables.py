"""Извлечь уровни чар, флаконы и обереги из копии таблиц клиента 27353744.

PYTHONPATH=../pob2_data/tool python3 tool/lightning_tables.py <каталог datc64>
"""
import hashlib
import json
import sys
from pathlib import Path

from client_catalog import Table

SOURCES = {
    "grantedeffects": (298, "16ee731c55e1234b457a8256565d191a50c7bd06921b297a2b853278b47e41b8"),
    "grantedeffectsperlevel": (120, "634f9750b603ab2db5a4966cc87f44df57962ee68953208f7bd135064fd1b6cd"),
    "baseitemtypes": (365, "97c20ec978a1ae67864b4cfa4755a0e60de1d043f2dad906b5f06e966874dee0"),
    "grantedeffectstatsets": (125, "742c5f4a607357b496754941eb4bbd1dc2ec28b40731258ab3d31b1829773bc4"),
    "grantedeffectstatsetsperlevel": (180, "f2c29dc7e84ab5fcc0b5ef56d277e1bdfc8a31553f4bcda85ea8efb56294f9c9"),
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
        raise ValueError(f"{name} не соответствует снимку 27353744")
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
