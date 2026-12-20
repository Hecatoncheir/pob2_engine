"""Действия нежити из таблиц GGG. Проверка снимка выполняется до чтения."""
import argparse
import json
import sys
from pathlib import Path

from companion_data import META, SKELETON, actions

HEAL = "HealSkeletonClericMinion"
ACTORS = {
    "husk": ("Zombies/PlayerSummoned/PlayerSummonedHusk", "MinionMeleeStep", "RaiseHuskTriggeredPoisonCloud"),
    "cleric": (SKELETON+"SkeletonClericPlayerSummoned_", HEAL, "ResurrectSkeletonClericMinion"),
    "brute": (SKELETON+"SkeletonBrutePlayerSummoned_", "BoneshatterBruteMinion", "ShatteringRoarSkeletalBruteMinion"),
}


def healing(table, pairs, effects):
    levels = table("grantedeffectstatsetsperlevel", 180)
    stats = table("stats", 106)
    group = effects.get(effects.index()[HEAL], 169)
    key = "skeletal_cleric_grants_base_life_regeneration_rate_per_minute"
    rates = {levels.get(i, 16): pairs(stats, levels, i, 124, 44)[key] for i in levels.referencing(group)}
    if set(rates) != set(range(1, 41)) or min(rates.values()) <= 0:
        raise ValueError("Изменилась шкала восстановления клерика")
    return rates


def generate(table, pairs):
    effects = table("grantedeffects", 298)
    monsters = table("monstervarieties", 1046)
    indices = monsters.index()
    selected = {v for _, *skills in ACTORS.values() for v in skills}
    blasts = {"bone": ("OfferingSpike/BoneOfferingSpike", "GSBoneOfferingExplosionMinion"),
              "beetle": ("Monsters/BeetleSwarmBeetlePlayerSummoned", "BeetleSwarmExplode")}
    selected.update(skill for _, skill in blasts.values())
    skills = actions(table, pairs, selected)
    base = table("defaultmonsterstats", 88)
    life = [base.get(i, 28) for i in range(base.count)]
    if len(life) != 100 or min(life) <= 0 or life != sorted(life):
        raise ValueError("Изменилась шкала здоровья союзников")
    data = dict(build=json.loads((META / "actions.json").read_bytes())["build"], life=life,
                healing=healing(table, pairs, effects), castMS=effects.get(effects.index()["RaiseHuskPlayer"], 76))
    for key, (name, basic, command) in ACTORS.items():
        i = indices["Metadata/Monsters/" + name]
        available = {effects.text(j) for j in monsters.array(i, 208)}
        if not {basic, command} <= available:
            raise ValueError(f"Изменились действия {name}")
        data[key] = dict(variety=monsters.text(i), damagePct=monsters.get(i, 280), lifePct=monsters.get(i, 284),
                         attackMS=monsters.get(i, 288), critPct=round(monsters.get(i, 875, 'f')*100, 2),
                         basic=skills[basic], command=skills[command])
    for key, (name, action) in blasts.items():
        i = indices["Metadata/Monsters/" + name]
        if effects.index()[action] not in monsters.array(i, 208):
            raise ValueError(f"Изменилось действие {name}")
        data[key] = skills[action]
    hound = indices["Metadata/Monsters/Hellhound/HellhoundPlayerSummoned"]
    data["houndLifePct"] = monsters.get(hound, 284)
    return data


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

    data = generate(table, pairs)
    (META / "undead.json").write_text(json.dumps(data, sort_keys=True, separators=(",", ":"))+"\n")


if __name__ == "__main__":
    main()
