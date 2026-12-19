"""Извлечение параметров самострелов из проверенных таблиц клиента 27491293."""
import argparse
import json
from pathlib import Path

from client_catalog import ROOT, Table
from client_meta import skill_levels
from client_resources import read

META = ROOT.parent / "internal/domain/clientmeta"


def extract(folder):
    def table(name, width):
        return Table(read(folder, name + ".datc64"), width)

    weapons = table("weapontypes", 56)
    bases = table("baseitemtypes", 365)
    reloads = {}
    for i in range(weapons.count):
        key = bases.text(weapons.get(i, 0))
        if "/Crossbows/" in key:
            reloads[key] = weapons.get(i, 52)
    if not reloads or not all(0 <= ms < 10000 for ms in reloads.values()):
        raise ValueError("Проверьте время перезарядки в WeaponTypes")

    actions = json.loads((META / "actions.json").read_bytes())
    effects = table("grantedeffects", 298)
    rows = effects.index()
    selected = {}
    for chains in actions["actions"].values():
        for chain in chains:
            if "CrossbowAmmoSkill" not in chain["root"].get("tags", []):
                continue
            for hit in chain.get("linked", []):
                if "CrossbowSkill" in hit.get("tags", []):
                    selected[hit["id"]] = rows[hit["id"]]
    levels = skill_levels(table, effects, selected)
    return dict(build=actions["build"], reloadMS=reloads, levels=levels)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path)
    parser.add_argument("--out", type=Path, default=META / "crossbows.json")
    args = parser.parse_args()
    args.out.write_bytes(json.dumps(extract(args.folder), sort_keys=True, separators=(",", ":")).encode())
