"""Действия постоянных приспешников из проверенных таблиц клиента 27491293."""
import argparse
import json
import struct
import sys
from pathlib import Path

META = Path(__file__).resolve().parents[2] / "internal/domain/clientmeta"
# Ключ навыка, разновидность существа, обычное действие и команда.
SKELETON = "Skeletons/PlayerSummoned/"
UNIQUE = "UniqueItemMonsters/"
ACTORS = {
    "SummonSkeletalFrostMagesPlayer": (SKELETON+"SkeletonFrostMagePlayerSummoned", "FrostBoltSkeletonMageMinion", "IceArmourSkeletonMageMinion"),
    "SummonSkeletalStormMagesPlayer": (SKELETON+"SkeletonStormMagePlayerSummoned_", "ArcSkeletonMageMinion", "DeathStormSkeletonStormMageMinion"),
    "SummonSkeletalArsonistsPlayer": (SKELETON+"SkeletonArsonistPlayerSummoned", "FireBombSkeletonMinion", "DestructiveLinkSkeletonBombadierMinion"),
    "SummonAzmerianWolfPlayer": (UNIQUE+"AzmerianPackleader/PackleaderWolfMinion", "MeleeAtAnimationSpeedWolfPackleader", "GreatHuntPackleaderMinion"),
    "SummonMistRavenPlayer": (UNIQUE+"MistRavenCompanion/MistRavenCompanion", "MistRavenDriveByAttack", "MistRavenCommandDiveBomb"),
    "SummonSpiralingConspiracyPlayer": ("Daemon/TangmazuRavensDaemon/TangmazuRavensDaemon", "ApplyTangmazuSwarmAuraPlayer", "TangmazuMadFlightMinion"),
    "SummonInfernalHoundPlayer": ("Hellhound/HellhoundPlayerSummoned", "MinionMelee", "GSPlayerHellHoundSuicideExplode"),
    "SummonFireDjinnPlayer": ("MarakethTimeDjinn/FireDjinn", "FlameSliceFireDjinn", "LivingBombFireDjinn"),
    "SummonWaterDjinnPlayer": ("MarakethWaterDjinn/WaterDjinn", "", "WaterBubbleWaterDjinn"),
    "SummonSandDjinnPlayer": ("MarakethSamdDjinn/SandDjinn", "", "KnifeThrowSandDjinn"),
    "CorpseBeetlesPlayer": ("Monsters/CorpseBeetlePlayerSummoned", "", "CorpseBeetleExplode"),
    "SupportingFirePlayer": ("Daemon/ArtilleryPlayer/SummonArtilleryDaemon", "", "DeathFromAboveDaemonMinion"),
}


# Одна команда героя ссылается на конкретное действие приспешника.
WATER = ACTORS["SummonWaterDjinnPlayer"][0]
FIRE = ACTORS["SummonFireDjinnPlayer"][0]
SAND = ACTORS["SummonSandDjinnPlayer"][0]
SQUIRE = "Companions/SquirePlayerSummoned"
ORDERS = {
    "CommandWaterDjinnGroundBurstPlayer": (WATER, "ChilledGroundBurstWaterDjinn"),
    "CommandWaterDjinnESRechargePlayer": (WATER, "ESRechargeForceRestartWaterDjinn"),
    "CommandWaterDjinnOasisPlayer": (WATER, "ChilledGroundOasisConvertWaterDjinn"),
    "CommandFireDjinnFireRunesPlayer": (FIRE, "FireRuneFireDjinn"),
    "CommandFireDjinnMeteorPlayer": (FIRE, "MeteorFireDjinn"),
    "CommandFireDjinnMassFusillade": (FIRE, "MassFusilladeFireDjinn"),
    "CommandSandDjinnExplosiveTeleportPlayer": (SAND, "ExplosiveTeleportSandDjinn"),
    "CommandSandDjinnHandSlamPlayer": (SAND, "HandSlamSandDjinn"),
    "CommandSquireLeapSlamPlayer": (SQUIRE, "LeapSlamSquire"),
    "CommandSquireShieldWallPlayer": (SQUIRE, "ShieldWallSquire"),
    "CommandSquireWarcryPlayer": (SQUIRE, "WarcrySquire"),
}


def factors(rows, i, stats):
    keys = [stats.text(x) for x in rows.array(i, 92)]
    modes = rows.array(i, 140, numbers=True)
    count, start = rows.get(i, 156), rows.get(i, 164)
    factors = struct.unpack_from(f"<{count}f", rows.extra, start)
    if any(v != 3 for v in modes[:count]) or count > len(keys):
        raise ValueError(f"Изменилась интерполяция у строки {i}")
    return dict(zip(keys, factors))


def actions(table, pairs, selected):
    effects = table("grantedeffects", 298)
    groups = table("grantedeffectstatsets", 125)
    levels = table("grantedeffectstatsetsperlevel", 180)
    uses = table("grantedeffectsperlevel", 120)
    stats = table("stats", 106)
    result = {}
    for i in range(effects.count):
        key = effects.text(i)
        if key not in selected:
            continue
        group = effects.get(i, 169)
        j = next(iter(levels.referencing(group)))
        row = next(iter(uses.referencing(i)))
        values = pairs(stats, groups, group, 40, 56)
        values.update(pairs(stats, levels, j, 124, 44))
        result[key] = dict(id=key, castMS=effects.get(i, 76), cooldownMS=uses.get(row, 28),
                           multipliers=[groups.get(group, k, "f") for k in (72, 76, 80)],
                           attack=10000+levels.get(j, 176, "i"), crit=levels.get(j, 20),
                           factors=factors(levels, j, stats), stats=values)
    if set(result) != selected:
        raise ValueError(selected-set(result))
    return result


PACKS = {
    "WolfPackPlayer": ("Wolves/WolfCompanionPlayerSummoned", "MeleeAtAnimationSpeedWolfCompanion", "WolfLeapAttackMinion"),
    "HyenaCacklePlayer": ("HyenaMonster/HyenaCompanionPlayerSummoned", "HyenaCompanionMelee", "HyenaHinderWhoopMinion"),
    "WerewolfPackPlayer": ("Werewolves/WerewolfCompanionPlayerSummoned", "MeleeAtAnimationSpeed", "GSBaronWolfSummonDeathExplodeMinion"),
}


LEADER = ("WolfPackleaderDashAttack", "WolfPackleaderLungeBite", "EGPackleaderPrimalInspiration")


def leader_actions(table, monsters, indices, skills):
    path = ACTORS["SummonAzmerianWolfPlayer"][0]
    row = indices["Metadata/Monsters/" + path]
    effects = table("grantedeffects", 298)
    available = {effects.text(j) for j in monsters.array(row, 208)}
    if not available.issuperset(LEADER):
        raise ValueError("Изменились действия волка азмири")
    return {name: skills[name] for name in LEADER}


def packs(table, monsters, indices, skills):
    effects = table("grantedeffects", 298)
    result = {}
    for key, (path, basic, special) in PACKS.items():
        i = indices["Metadata/Monsters/" + path]
        available = {effects.text(j) for j in monsters.array(i, 208)}
        if not {basic, special} <= available:
            raise ValueError(f"Изменились действия стаи {key}")
        result[key] = dict(variety=monsters.text(i), damagePct=monsters.get(i, 280),
                           attackMS=monsters.get(i, 288), critPct=round(monsters.get(i, 875, 'f') * 100, 2),
                           basic=skills[basic], command=skills[special])
    return result


def generate(table, pairs, build):
    monsters = table("monstervarieties", 1046)
    indices = monsters.index()
    constants = table("gameconstants", 16)
    k = constants.index()["SkillDamageBaseEffectiveness"]
    scale = constants.get(k, 8, "i") / constants.get(k, 12, "i")
    selected = {v for _, *skills in ACTORS.values() for v in skills if v}
    selected.update(skill for _, skill in ORDERS.values())
    selected.update(skill for _, *pair in PACKS.values() for skill in pair)
    selected.update(LEADER)
    skills = actions(table, pairs, selected)
    result = {}
    for name, (path, basic, command) in ACTORS.items():
        i = indices["Metadata/Monsters/" + path]
        result[name] = dict(variety=monsters.text(i), damagePct=monsters.get(i, 280),
                            attackMS=monsters.get(i, 288), basic=skills.get(basic), command=skills[command])
    orders = {}
    for key, (path, name) in ORDERS.items():
        i = indices["Metadata/Monsters/" + path]
        orders[key] = dict(variety=monsters.text(i), damagePct=monsters.get(i, 280),
                           attackMS=monsters.get(i, 288), command=skills[name])
    return dict(build=build, scale=scale, actors=result, orders=orders,
                packs=packs(table, monsters, indices, skills),
                leader=leader_actions(table, monsters, indices, skills))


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

    build = json.loads((META / "actions.json").read_bytes())["build"]
    data = generate(table, pairs, build)
    (META / "companions.json").write_text(json.dumps(data, sort_keys=True, separators=(",", ":"))+"\n")


if __name__ == "__main__":
    main()
