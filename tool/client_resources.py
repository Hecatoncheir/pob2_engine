"""Собирает автономные параметры ресурсов из отдельного снимка Steam 27615557."""
import argparse
import hashlib
import json
import re
from collections import defaultdict
from pathlib import Path

from client_catalog import ROOT, Table, checked

OUTPUT = ROOT.parent / "internal/domain/resource/client.json"
SHA256 = {
    "mods.datc64": "c031f394e49a1e281abd2831849228072335429770810e49347b93aaacb15cc0",
    "monstervarieties.datc64": "e7b1d55750aa9422b3d772e96a7fbb7c0ff843e5762256494580d5aeac855915",
    "miniongemlevelscaling.datc64": "8cc93b694637f6ca9249b869f71508b0eb1b5dccc42ff6e8d0bd1a49675feb10",
    "playerminionintrinsicstats.datc64": "c60abd7658c76132146cc49963033753724194ee323a9bd7610f1db4e5a33911",

    "costtypes.datc64": "cd5aa7324e6a1419e2199d9b30d33272a698b4df485c8d8db7e6fa169e617f3f",
    "weapontypes.datc64": "7db3e5027e0805cd2dd8624d5ede2e1649a8c79fd7fd0db5a7c9d1a46d7a1d4b",
    "resistancepenaltyperarealevel.datc64": "1c5a86767cc2e35b8ae35d188ed902bc6daa352c5217fe44f2d45980250dc5b5",
    "stat_descriptions.csd": "aa1ce0eeb7965cb511f1be421cd2ee67f89365803a464dc71d2b6fb06385744a",
    "activeskills.datc64": "4d580fa771763508b74f8721910b44caa9581380a8af742e760c24b8b2d56a17",
    "activeskilltype.datc64": "f1af9a5791be53705ef0ad4ccb6df52cc2696f7a0c12d009be2cd9370f91fe19",
    "gameconstants.datc64": "94dbc58291e6540b363b82a9df2763c8e6bb285a4948e6680c84537f59d44569",
    "grantedeffectqualitystats.datc64": "f2df6b33b8c53f89d265a60eb33c6aeb02198b6b82f0a228a5071d02c74b3524",
    "shieldtypes.datc64": "93e389a54bea1fc2f15d0a59365753ba791d8de4f4ece7c1e95c5f0f88fbf852",
    "defaultmonsterstats.datc64": "eed7d6de8bd409780a8727f7a41522928faec2afdb5e605dc6d813daad3a19ca",
    "character.ot": "22d71cbc829ae27ae11676116b26cb380a63b600e542dfb83df27ded3aa7f2cc",
    "characters.datc64": "7666f99747aca9bbeb94d96a0e0f61f6a488de2ac30a74b496e4b702015d9a76",
    "keywordpopups.datc64": "376c0b9d12d2e8d7a74ab50f4f86c2d4348d58b21be4294ab5f0e765f69864d0",
    "grantedeffectsperlevel.datc64": "de91f47f6bba6c23f92830d62513e7b337c3120e0e4473797bf5c8a8943d7be6",
    "itemspirit.datc64": "9e2d4f30412d0be11ecb456061da91fc3d15985a4738337e47ded5cfba497980",
}


def read(root, name):
    data = (root / name).read_bytes()
    if name not in SHA256:
        # Общие идентификаторы должны совпасть с версией основного каталога.
        return checked(name, data)
    if hashlib.sha256(data).hexdigest() != SHA256[name]:
        raise ValueError(f"Другая версия файла {name}")
    return data


def growth(root):
    template = read(root, "character.ot").decode("utf-16")
    keywords = read(root, "keywordpopups.datc64").decode("utf-16le", errors="ignore")

    def value(text, pattern):
        return int(re.search(pattern, text)[1])

    return {
        "lifePerLevel": value(template, r"\blife_per_level = (\d+)"),
        "manaPerLevel": value(template, r"\bmana_per_level = (\d+)"),
        "lifePerStrength": value(keywords, r"\+(\d+) to maximum Life per 1 Strength"),
        "manaPerIntelligence": value(keywords, r"\+(\d+) to maximum Mana per 1 Intelligence"),
    }


TAGS = {"AppliesCurse", "Banner", "Minion", "CreatesMinion", "Companion", "Herald", "Meta",
        "CreatesSkeletonMinion", "Persistent"}
RULES = {
    "blasphemy_base_spirit_reservation_per_socketed_curse": "perCurse",
    "enduring_legacy_base_spirit_reservation_per_socketed_banner": "perBanner",
    "skill_reserves_X_life_permyriad_per_spirit_instead_of_spirit": "lifePerSpirit",
    "first_X_minions_have_0_base_spirit_reservation": "freeMinions",
}


def gem_links(table, base):
    skills = table("skillgems", 250)
    gems = table("gemeffects", 146)
    for i in range(skills.count):
        links = skills.array(i, 140)
        if links:
            yield base.text(skills.get(i, 0)), gems.get(links[0], 16)


def reservations(table, links):
    levels = table("grantedeffectsperlevel", 120)
    costs = defaultdict(dict)
    for i in range(levels.count):
        costs[levels.get(i, 0)][levels.get(i, 16)] = levels.get(i, 84)
    result = {}
    for key, effect in links.items():
        by_level = costs[effect]
        if any(by_level.values()):
            result[key] = [by_level.get(level, -1) for level in range(1, max(by_level) + 1)]
    return result


def skill_rules(table, links):
    effects = table("grantedeffects", 298)
    sets = table("grantedeffectstatsets", 125)
    stats = table("stats", 106)
    active = table("activeskills", 348)
    types = table("activeskilltype", 24)
    result = {}
    for key, effect in links.items():
        if effect >= effects.count:
            continue
        row = effects.get(effect, 80)
        group = effects.get(effect, 169)
        rule = {}
        if row < active.count:
            tags = {types.text(ref) for ref in active.array(row, 64)}
            if TAGS & tags:
                rule["tags"] = sorted(TAGS & tags)
        if group < sets.count:
            pairs = zip(sets.array(group, 40), sets.array(group, 56, numbers=True))
            rule.update({RULES[name]: value for ref, value in pairs
                         if (name := stats.text(ref)) in RULES})
        if rule:
            result[key] = rule
    return result


def sceptres(table, base):
    spirit = table("itemspirit", 20)
    ru = table("ru-baseitemtypes", 365)
    index = ru.index()
    result = {}
    for i in range(spirit.count):
        item = spirit.get(i, 0)
        names = [base.text(item, 32), ru.text(index[base.text(item)], 32)]
        for name in names:
            value = spirit.get(i, 16)
            if result.setdefault(name, value) != value:
                raise ValueError(f"Разные значения духа для {name}")
    return result


def build(root):
    def table(name, size):
        return Table(read(root, name + ".datc64"), size)

    chars = table("characters", 672)
    base = table("baseitemtypes", 365)
    links = dict(gem_links(table, base))
    classes = {chars.text(i, 8): dict(life=chars.get(i, 32), mana=chars.get(i, 36))
               for i in range(chars.count)}
    return dict(build="27615557", **growth(root), classes=classes,
                sceptres=sceptres(table, base), reservation=reservations(table, links),
                rules=skill_rules(table, links))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("snapshot", type=Path)
    data = build(parser.parse_args().snapshot)
    OUTPUT.write_text(json.dumps(data, sort_keys=True, ensure_ascii=False, separators=(",", ":"))+"\n")
    print("Классов", len(data["classes"]), "камней с резервом", len(data["reservation"]))
