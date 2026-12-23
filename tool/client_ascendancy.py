"""Дополнительные свойства качества и рун по таблицам клиента 27615557."""
import argparse
import hashlib
import json
from pathlib import Path

from client_catalog import Table
from client_combat import pairs


SHA256 = {
    "mods": "c031f394e49a1e281abd2831849228072335429770810e49347b93aaacb15cc0",
    "grantedeffectqualitystats.datc64": "f2df6b33b8c53f89d265a60eb33c6aeb02198b6b82f0a228a5071d02c74b3524",
    "grantedeffects.datc64": "eb078ded4bfed94af16b5a96295c339d4902035070cfdd06790e5cc60a4abddd",
    "stats.datc64": "48b9ee99391cdd7572432875b410b14527d0d039ccea7ade4d1ea79794b5f3a3",
    "baseitemtypes": "1810d55442d882e134b47ca432d91ee6198d5906216d2b9decf53af956d887fa",
    "soulcores": "1c30e3ba9657809efe0b311230e346aa691dc319b2e8b208b80e0f1ac5e1ea6b",
    "soulcorestats": "1e0fe9b04c33032f14ff60fd2f28b6d5a779232475e5b90bfae9c181cfed5e43",
    "stats": "48b9ee99391cdd7572432875b410b14527d0d039ccea7ade4d1ea79794b5f3a3",
}


def load(folder, name, size):
    raw = (folder / name).read_bytes()
    if hashlib.sha256(raw).hexdigest() != SHA256[name]:
        raise ValueError(f"Другая версия файла {name}")
    return Table(raw, size)


def quality(folder):
    stats = load(folder, "stats.datc64", 106)
    effects = load(folder, "grantedeffects.datc64", 298)
    rows = load(folder, "grantedeffectqualitystats.datc64", 144)
    return {effects.text(rows.get(i, 0)): pairs(stats, rows, i, 96, 112)
            for i in range(rows.count) if rows.get(i, 96)}


def bonded(folder):
    stats = load(folder, "stats", 106)
    base = load(folder, "baseitemtypes", 365)
    cores = load(folder, "soulcores", 98)
    props = load(folder, "soulcorestats", 96)
    result = {}
    for i in range(props.count):
        item = base.text(cores.get(props.get(i, 0), 0))
        slot = props.get(i, 16)
        if not props.get(i, 64) or slot not in (0, 1, 3, 4):
            continue
        key = f"{item.split('/')[-1]}.{slot}"
        if key in result:
            raise ValueError(f"Повторный ключ вставки {key}")
        result[key] = pairs(stats, props, i, 64, 80)
    return result


def stonefist(folder):
    stats = load(folder, "stats", 106)
    mods = load(folder, "mods", 693)
    index = mods.index()
    result = {}
    families = [(name, name[:3], "additional_" + name.lower())
                for name in ("Strength", "Dexterity", "Intelligence")]
    families.extend([("IncreasedLife", "LifeBonus", "base_maximum_life"),
                     ("IncreasedMana", "ManaBonus", "base_maximum_mana")])
    for family, key, expected in families:
        ranges = []
        for tier in range(1, 25):
            name = f"{family}{tier}"
            if name not in index or "HandWraps" + name not in index:
                continue
            src, dst = index[name], index["HandWraps" + name]
            if stats.text(mods.get(src, 30)) != expected:
                raise ValueError(f"Другая характеристика у {name}")
            ranges.append(dict(low=mods.get(src, 126), high=mods.get(src, 130),
                               start=mods.get(dst, 126, "i"), end=mods.get(dst, 130, "i"),
                               stat=stats.text(mods.get(dst, 30))))
        result[key] = ranges
    implicit = index["HandWrapsImplicitLocalBaseEvasionAndEnergyShieldPerLevel"]
    if [mods.get(implicit, offset) for offset in (126, 130, 134, 138)] != [3, 3, 1, 1]:
        raise ValueError("Изменились базовые свойства Каменных кулаков")
    return result


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("skills", type=Path)
    parser.add_argument("runes", type=Path)
    args = parser.parse_args()
    output = Path(__file__).resolve().parents[1] / "internal/engine/ascendancy_stats.json"
    values = {"quality": quality(args.skills), "bonded": bonded(args.runes), "stonefist": stonefist(args.runes)}
    output.write_text(json.dumps(values, sort_keys=True, indent=2) + "\n")
