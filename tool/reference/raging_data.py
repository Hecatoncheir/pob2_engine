"""Извлечь параметры атаки неистового духа из снимка клиента 27491293."""
import json
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from companion_data import actions


def extract(tools, folder):
    sys.path.insert(0, str(tools.resolve()))
    from client_catalog import Table
    from client_combat import pairs
    from pins import read

    def table(name, width):
        return Table(read(folder, name + ".datc64"), width)

    monsters, mods, stats = table("monstervarieties", 1046), table("mods", 693), table("stats", 106)
    monster = monsters.index()["Metadata/Monsters/RagingSpirit/RagingSpiritPlayerSummoned"]
    mod = mods.index()["MonsterSummonedSkullFastAttack1"]
    if mod not in monsters.array(monster, 408):
        raise ValueError("У духа отсутствует ожидаемый модификатор атаки")
    if stats.text(mods.get(mod, 30)) != "active_skill_attack_speed_+%_final":
        raise ValueError("Изменился модификатор атаки духа")
    low, high = (mods.get(mod, offset, "i") for offset in (126, 130))
    if low != high:
        raise ValueError("Скорость атаки духа больше не фиксирована")
    return {"build": "27491293", "variety": monsters.text(monster),
            "moveSpeed": monsters.get(monster, 24), "attackReach": monsters.get(monster, 36),
            "damagePct": monsters.get(monster, 280), "attackMS": monsters.get(monster, 288),
            "attackSpeedMore": low, "basic": actions(table, pairs, {"MinionMeleeStep"})["MinionMeleeStep"]}


if __name__ == "__main__":
    value = extract(Path(sys.argv[1]), Path(sys.argv[2]))
    print(json.dumps(value, sort_keys=True, separators=(",", ":")))
