"""Данные персонажа, предметов и базового времени применения из клиента 27353744."""
import argparse
import hashlib
import json
import re
from pathlib import Path

from client_catalog import ROOT, Table, items
from client_resources import gem_links, read

OUTPUT = ROOT.parent / "internal/domain/clientmeta/client.json"
CATALOG = "a48c4d61c518f2b6c8b7cc0f318632961c13cbe73d75c9008b4bdd809f8dcff6"


def equipment(table, base, expected):
    data = {"baseitemtypes": base, "ru-baseitemtypes": table("ru-baseitemtypes", 365),
            "armourtypes": table("armourtypes", 40)}
    attrs = table("attributerequirements", 28)
    weapons = table("weapontypes", 56)
    requirements = {attrs.get(i, 0): [attrs.get(i, off) for off in (16, 24, 20)]
                    for i in range(attrs.count)}
    damage = {weapons.get(i, 0): [weapons.get(i, off) for off in (40, 44, 36, 16)]
              for i in range(weapons.count)}
    index = base.index()
    for entry, reference in zip(items(data, include_id=True), expected, strict=True):
        key = entry.pop("id")
        if entry != reference:
            raise ValueError(f"Данные базы {key} отличаются от каталога")
        row = index[key]
        item = {"id": key}
        if any(requirements.get(row, [])):
            item["requires"] = requirements[row]
        if row in damage:
            item["weapon"] = damage[row]
        yield item


# Отбираем только проверенные попадания. Урон горящей земли имеет другой смысл.
EXPLOSIONS = {
    "BallLightningInfusedExplosionPlayer": ("fire", "Взрыв с усилением огнём"),
    "FrostboltExplosionPlayer": ("cold", "Взрыв"),
}


def variants(table, effects, links):
    groups = table("grantedeffectstatsets", 125)
    per = table("grantedeffectstatsetsperlevel", 180)
    stats = table("stats", 106)
    ids = {i: EXPLOSIONS[groups.text(i)] for i in range(groups.count)
           if groups.text(i) in EXPLOSIONS}
    damage = {key: {} for key in ids}
    for i in range(per.count):
        group = per.get(i, 0)
        if group not in ids:
            continue
        kind = ids[group][0]
        values = dict(zip((stats.text(ref) for ref in per.array(i, 92)),
                          per.array(i, 28, numbers=True)))
        low, high = (values[f"spell_{side}_base_{kind}_damage"]
                     for side in ("minimum", "maximum"))
        damage[group][per.get(i, 16)] = [kind, low, high]
    result = {}
    for key, row in links.items():
        for index, group in enumerate(effects.array(row, 185), 2):
            if group in ids:
                result.setdefault(key, {})[index] = dict(
                    label=ids[group][1], effect=groups.text(group), damage=damage[group])
    if not result:
        raise ValueError("Нет проверенных вариантов умений")
    return result


def build(root, catalog):
    def table(name, size):
        return Table(read(root, name + ".datc64"), size)

    raw = catalog.read_bytes()
    if hashlib.sha256(raw).hexdigest() != CATALOG:
        raise ValueError("Неизвестный каталог")
    reference = json.loads(raw)
    base = table("baseitemtypes", 365)
    template = read(root, "character.ot").decode("utf-16")
    keywords = read(root, "keywordpopups.datc64").decode("utf-16le", errors="ignore")
    trials = re.search(r"You can obtain (\d+) sets of (\d+) Ascendancy Points", keywords)
    effects = table("grantedeffects", 298)
    wanted = {g["id"] for g in reference["gems"] if g.get("damage") and not g["support"]}
    links = {k: i for k, i in gem_links(table, base) if k in wanted and i < effects.count}
    casts = {key: effects.get(row, 76, "i") for key, row in links.items()
             if effects.get(row, 76, "i") > 0}
    return dict(build="27353744", catalog=CATALOG, casts=casts, variants=variants(table, effects, links), trials=int(trials[1]),
                perTrial=int(trials[2]), evasion=int(re.search(r"base_evasion_rating = (\d+)", template)[1]),
                items=list(equipment(table, base, reference["items"])))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("snapshot", type=Path)
    parser.add_argument("catalog", type=Path)
    args = parser.parse_args()
    data = build(args.snapshot, args.catalog)
    OUTPUT.write_text(json.dumps(data, sort_keys=True, separators=(",", ":"))+"\n")
    print("Баз", len(data["items"]), "заклинаний с базовым временем", len(data["casts"]))
