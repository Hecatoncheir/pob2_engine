"""Извлечь уровни чар, флаконы и обереги из копии таблиц клиента 27615557.

PYTHONPATH=../pob2_data/tool python3 tool/lightning_tables.py <каталог datc64>
"""
import hashlib
import json
import sys
from pathlib import Path

from client_catalog import Table

SOURCES = {
    "grantedeffects": (298, "eb078ded4bfed94af16b5a96295c339d4902035070cfdd06790e5cc60a4abddd"),
    "grantedeffectsperlevel": (120, "de91f47f6bba6c23f92830d62513e7b337c3120e0e4473797bf5c8a8943d7be6"),
    "baseitemtypes": (365, "1810d55442d882e134b47ca432d91ee6198d5906216d2b9decf53af956d887fa"),
    "grantedeffectstatsets": (125, "023c9a19de9fef90d9c04bc9bfa80886dd2ee8626c6bc5a9edab183c9d40651b"),
    "grantedeffectstatsetsperlevel": (180, "e6a84ebef630718c4eed29e43cffbc04d9ae798e10d21b9c3cf36ef341e65dbe"),
    "stats": (106, "48b9ee99391cdd7572432875b410b14527d0d039ccea7ade4d1ea79794b5f3a3"),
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
        raise ValueError(f"{name} не соответствует снимку 27615557")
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
