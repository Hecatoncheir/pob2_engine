"""Шкалы накопления состояний. Читаем проверенную копию клиента 27398086."""

import argparse
import json
from pathlib import Path
from statistics import median

from client_catalog import ROOT, Table
from client_resources import read

META = ROOT.parent / "internal/domain/clientmeta"


def rarity_modifiers(mods, stats):
    values = {}
    index = mods.index()
    for rank in ("magic", "rare", "unique"):
        row = index[f"Monster{rank.title()}2"]
        if stats.text(mods.get(row, 62)) != "poise_threshold_+%_final_from_rarity":
            raise ValueError(f"Изменилась поправка для {rank}")
        low, high = (mods.get(row, x, "i") for x in (142, 146))
        if low != high or low < 0:
            raise ValueError(f"Ожидалось фиксированное значение для {rank}")
        values[rank] = low
    return values


def profiles(rows, monsters):
    index = rows.index()
    pct = {}
    for key in monsters:
        i = index[key]
        value = rows.get(i, 871, "i")
        if not 0 < value <= 10000 or rows.text(i, 272) != monsters[key]["name"]:
            raise ValueError(f"Изменились поля MonsterVarieties для {key}")
        pct[key] = value
    medians = {
        kind: median(pct[k] for k, m in monsters.items() if m["kind"] == kind)
        for kind in ("mapBoss", "pinnacle")
    }
    return pct, medians


def extract(folder):
    def table(name, width):
        return Table(read(folder, name + ".datc64"), width)

    source = json.loads((META / "encounters.json").read_bytes())
    rows = table("defaultmonsterstats", 88)
    for column in (20, 48, 52):
        values = [rows.get(i, column) for i in range(rows.count)]
        if values != source["referenceCurves"][str(column)]:
            raise ValueError("Шкалы отличаются от encounters.json")
    mods = rarity_modifiers(table("mods", 693), table("stats", 106))
    pct, medians = profiles(table("monstervarieties", 1046), source["monsters"])
    constants = table("gameconstants", 16)
    keys = constants.index()
    scales = {}
    for name in ("Freeze", "Electrocute", "HeavyStun"):
        i = keys[name + "DamageScale"]
        scales[name] = constants.get(i, 8, "i") / constants.get(i, 12, "i")
    if scales["Electrocute"] != source["electrocution"]["ElectrocuteDamageScale"]:
        raise ValueError("Коэффициент электризации отличается от encounters.json")
    effects = table("grantedeffects", 298)
    roll = effects.get(effects.index()["DodgeRollPlayer"], 76)
    if not 0 < roll < 5000:
        raise ValueError("Проверьте время кувырка")
    return dict(build=source["build"], rarity=mods, monsters=pct, medians=medians, scale=scales, rollMS=roll)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path)
    parser.add_argument("--out", type=Path, default=META / "poise.json")
    args = parser.parse_args()
    args.out.write_text(json.dumps(extract(args.folder), sort_keys=True, separators=(",", ":")) + "\n", encoding="utf-8")
