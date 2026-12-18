"""Действия Призыва оружия и множители резерва поддержек, клиент 27398086."""
import argparse
import json
import sys
from pathlib import Path

from companion_data import META, actions

# Для рывка и взмаха меча перезарядка принадлежит первому действию,
# а множитель атаки записан в действии попадания.
ATTACKS = {
    "mace": ("GAAnimateWeaponMaceSlam", ""),
    "staff": ("GAAnimateWeaponQuarterstaffSweep", ""),
    "talisman": ("GAManifestWeaponTalismanRake", ""),
    "dagger": ("GAManifestWeaponDaggerCorruptionStab", ""),
    "spear": ("DTTAnimateWeaponSpearDashStab", "DTTAnimateWeaponSpearDashStabImpact"),
    "sword": ("GTManifestWeaponSwordEchoSwipe1H", "EDAManifestWeaponSwordSwing1H"),
    "two_hand_sword": ("GTManifestWeaponSwordEchoSwipe2H", "EDAManifestWeaponSwordSwing2H"),
}


def generate(table, pairs):
    ids = {v for pair in ATTACKS.values() for v in pair if v}
    data = actions(table, pairs, ids)
    variants = {}
    for kind, (source, hit) in ATTACKS.items():
        skill = data[source]
        impact = data[hit or source]
        variants[kind] = dict(source=source, hit=impact["id"], cooldownMS=skill["cooldownMS"],
                              attack=impact["attack"], stats=skill["stats"] | impact["stats"])
    return dict(build="27398086", variants=variants, reservation=reservation(table))


def reservation(table):
    effects = table("grantedeffects", 298)
    rows = table("grantedeffectsperlevel", 120)
    multipliers = {}
    for i in range(rows.count):
        value = rows.get(i, 112)
        if value == 100:
            continue
        key = effects.text(rows.get(i, 0))
        if key.startswith("Support"):
            multipliers.setdefault(key, {})[rows.get(i, 16)] = value
    return multipliers


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("tools", type=Path)
    parser.add_argument("tables", type=Path)
    args = parser.parse_args()
    sys.path.insert(0, str(args.tools.resolve()))
    from client_catalog import Table
    from client_combat import pairs
    from pins import read

    def table(name, width):
        return Table(read(args.tables, name+".datc64"), width)

    raw = json.dumps(generate(table, pairs), sort_keys=True, indent=2)
    (META / "manifest.json").write_text(raw+"\n")


if __name__ == "__main__":
    main()
