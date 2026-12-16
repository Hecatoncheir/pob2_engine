"""Собирает автономные параметры ресурсов из отдельного снимка Steam 27398086."""
import argparse
import hashlib
import json
import re
from collections import defaultdict
from pathlib import Path

from client_catalog import ROOT, Table, checked

OUTPUT = ROOT.parent / "internal/domain/resource/client.json"
SHA256 = {
    "mods.datc64": "fc4c9abf2df2ba5b9ae8e5d152a58af4987c7d74a492091463febbdcae5d2744",
    "monstervarieties.datc64": "0091c4fad43425484501972b03aff9b04204d23d22a09afcd16fa6bccab9438c",
    "miniongemlevelscaling.datc64": "8cc93b694637f6ca9249b869f71508b0eb1b5dccc42ff6e8d0bd1a49675feb10",
    "playerminionintrinsicstats.datc64": "cffd18b6e601f92998f6fb90f5dd8b8cd4d50642685e542b8d0ce8793e21f528",

    "costtypes.datc64": "a69ce9b7de98a20024093834222ee11d4587c99bb205eae4078f0ebdd9bad044",
    "weapontypes.datc64": "1d348783047a24b26c1264c3c7abc19ec9af543ddf3e5714da153e3dcb9e6a5b",
    "resistancepenaltyperarealevel.datc64": "1c5a86767cc2e35b8ae35d188ed902bc6daa352c5217fe44f2d45980250dc5b5",
    "stat_descriptions.csd": "b795a9e64755348d30c36d28be91bdd42eda4dc16247452007cd9fce6e6d94e4",
    "activeskills.datc64": "ad40ae6335df639392c66ccb8cd7e3500d77abcf65b9143970b27eaca513cbf3",
    "activeskilltype.datc64": "f7c207a1138c18657ee7ada1a4307bc438030408199fb79bcf558ffb176c5a64",
    "gameconstants.datc64": "e739efb87e4da9b6e9819d804ac18e258f6c8ec51b383ffcecfab890a7384577",
    "grantedeffectqualitystats.datc64": "1eb9fa2d203fa10768b8a0c6d2f2d89f38f317b75dd07b067ebe1777af55d403",
    "shieldtypes.datc64": "723a07ea8983e3f8de8e1c13e3839d777b54b32d55800e85b9d860b8f6fadcc4",
    "defaultmonsterstats.datc64": "eed7d6de8bd409780a8727f7a41522928faec2afdb5e605dc6d813daad3a19ca",
    "character.ot": "00b034ffba1097335eaa0ee370c0aeec4b2f7acea91f8c55ab313788dc30a40b",
    "characters.datc64": "0602b415ea144830f2a829ded34225542ec9c7c4ff45380b0237067b1f6a2d10",
    "keywordpopups.datc64": "31cbb2da6f99361d593bdc6eb4946fad7979464c61244e0e5124a65eca3fd0ba",
    "grantedeffectsperlevel.datc64": "9ea7c453f127d1754a27da535b2c582ec8fe2bb88649aa480db01ef77c975c6d",
    "itemspirit.datc64": "1cfd61e58631f39d7026a3941dde3d3f197aed2584a245aec05ef17b18890eb7",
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
    return dict(build="27398086", **growth(root), classes=classes,
                sceptres=sceptres(table, base), reservation=reservations(table, links),
                rules=skill_rules(table, links))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("snapshot", type=Path)
    data = build(parser.parse_args().snapshot)
    OUTPUT.write_text(json.dumps(data, sort_keys=True, ensure_ascii=False, separators=(",", ":"))+"\n")
    print("Классов", len(data["classes"]), "камней с резервом", len(data["reservation"]))
