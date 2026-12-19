"""Собирает автономные параметры ресурсов из отдельного снимка Steam 27491293."""
import argparse
import hashlib
import json
import re
from collections import defaultdict
from pathlib import Path

from client_catalog import ROOT, Table, checked

OUTPUT = ROOT.parent / "internal/domain/resource/client.json"
SHA256 = {
    "mods.datc64": "f46a2eeaa13b4d2faedbf2fec1f61fd052c1081d86d7cf69cb446b1801b3129a",
    "monstervarieties.datc64": "a75884025fab2415c5132babb30f9ba0d5c9c5935873e3c958b9ea5052ae8a5f",
    "miniongemlevelscaling.datc64": "8cc93b694637f6ca9249b869f71508b0eb1b5dccc42ff6e8d0bd1a49675feb10",
    "playerminionintrinsicstats.datc64": "cffd18b6e601f92998f6fb90f5dd8b8cd4d50642685e542b8d0ce8793e21f528",

    "costtypes.datc64": "a69ce9b7de98a20024093834222ee11d4587c99bb205eae4078f0ebdd9bad044",
    "weapontypes.datc64": "1d348783047a24b26c1264c3c7abc19ec9af543ddf3e5714da153e3dcb9e6a5b",
    "resistancepenaltyperarealevel.datc64": "1c5a86767cc2e35b8ae35d188ed902bc6daa352c5217fe44f2d45980250dc5b5",
    "stat_descriptions.csd": "343c97b6f3a1deb658b66b627711dd594d9306d70c6947367d40465d927974f4",
    "activeskills.datc64": "b3830d34467ccd92ab9f4d69f88e453592fa0374d2b1ee920f9a882c3c88a458",
    "activeskilltype.datc64": "f7c207a1138c18657ee7ada1a4307bc438030408199fb79bcf558ffb176c5a64",
    "gameconstants.datc64": "e739efb87e4da9b6e9819d804ac18e258f6c8ec51b383ffcecfab890a7384577",
    "grantedeffectqualitystats.datc64": "c5c583223ace5a3768e163edf5d85d051e7fca11ddaeb888f123f9814992a287",
    "shieldtypes.datc64": "723a07ea8983e3f8de8e1c13e3839d777b54b32d55800e85b9d860b8f6fadcc4",
    "defaultmonsterstats.datc64": "eed7d6de8bd409780a8727f7a41522928faec2afdb5e605dc6d813daad3a19ca",
    "character.ot": "00b034ffba1097335eaa0ee370c0aeec4b2f7acea91f8c55ab313788dc30a40b",
    "characters.datc64": "fd860d8390911b6266eb49a49e925cfefaea720f99dab323ddf503f226849b23",
    "keywordpopups.datc64": "37a4916835214a09dbbec4568c62bdbfc367a571ce0520b9461a1e126ea29f2c",
    "grantedeffectsperlevel.datc64": "7c1c8dcf2add4206b4fb27dcc5492cde367e642a048ab64f83386e5f255f2930",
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
    return dict(build="27491293", **growth(root), classes=classes,
                sceptres=sceptres(table, base), reservation=reservations(table, links),
                rules=skill_rules(table, links))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("snapshot", type=Path)
    data = build(parser.parse_args().snapshot)
    OUTPUT.write_text(json.dumps(data, sort_keys=True, ensure_ascii=False, separators=(",", ":"))+"\n")
    print("Классов", len(data["classes"]), "камней с резервом", len(data["reservation"]))
