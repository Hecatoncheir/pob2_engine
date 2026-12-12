"""Собирает автономные данные из локального data.json выпуска GGG 1.0.0."""
import argparse
import gzip
import hashlib
import json
import re
from collections import Counter
from pathlib import Path

SHA256 = "765bcfa6f95d7361d8f0dbd820a38b32fe0a02ecf616bfbac75eba4b8e0f5966"
OUTPUT = Path(__file__).resolve().parents[1] / "internal/domain/native/tree.json.gz"

# Совпадение должно быть полным. Например, прибавка при оглушении
# противника не должна стать постоянным бонусом к урону.
PATTERNS = {
    "+# to any [Attributes|Attribute]": "choice",
    "+# to [Strength]": "strength",
    "+# to [Dexterity]": "dexterity",
    "+# to [Intelligence]": "intelligence",
    "+# to [Armour]": "armour",
    "+# to [Evasion|Evasion Rating]": "evasion",
    "+# to maximum [EnergyShield|Energy Shield]": "energyShield",
    "#% increased [Armour]": "armourPct",
    "#% increased [Evasion|Evasion Rating]": "evasionPct",
    "#% increased maximum [EnergyShield|Energy Shield]": "energyShieldPct",
    "#% increased [Armour] and [Evasion] Rating": "armourPct evasionPct",
    "#% increased [Stun] Buildup": "stunPct",
    "Regenerate #% of maximum Life per second": "regenPct",
    "#% increased Damage": "damage",
    "#% increased [Melee] Damage": "melee",
    "#% increased [Attack] Damage": "attack",
    "#% increased [Projectile] Damage": "projectile",
    "#% increased [Spell] Damage": "spell",
    "#% increased [Physical] Damage": "physical",
    "#% increased [Cold] Damage": "cold",
    "#% increased [Fire] Damage": "fire",
    "#% increased [Lightning] Damage": "lightning",
    "#% increased [Chaos] Damage": "chaos",
    "#% increased [ElementalDamage|Elemental Damage]": "elemental",
    "#% increased [Attack] Speed": "attackSpeed",
    "#% increased Cast Speed": "castSpeed",
    "#% increased [SkillSpeed|Skill Speed]": "skillSpeed",
}
EXCLUDE = {"isMastery", "isBlighted", "unlockConstraint", "ascendancyId",
           "isFree", "isMultipleChoice", "isMultipleChoiceOption",
           "isMultipleChoiceVariant", "multipleChoiceParent"}


def passive(node):
    total = Counter()
    unknown = 0
    for line in node["stats"]:
        match = re.search(r"\d+(?:\.\d+)?", line)
        pattern = re.sub(r"\d+(?:\.\d+)?", "#", line)
        if not match or pattern not in PATTERNS:
            unknown += 1
            continue
        for key in PATTERNS[pattern].split():
            total[key] += float(match[0])
    return dict(id=node["id"], name=node["name"], icon=node.get("icon", ""), stats=total, lines=node['stats'],
                unknown=unknown or int(not node["stats"]))


def build(tree):
    nodes = tree["nodes"]
    allowed = {k for k, v in nodes.items() if v.get("id") and not EXCLUDE.intersection(v)}
    starts = {i: int(k) for k, v in nodes.items() for i in v.get("classStartIndex", [])}
    classes = {}
    for i, item in enumerate(tree["classes"]):
        if not item.get("ascendancies"):
            continue
        pairs = item.get("overridePairs") or {}
        overrides = {k: passive(tree["skillOverrides"][str(v)])
                     for k, v in pairs.items() if k in allowed}
        classes[item["name"]] = dict(start=starts[i], overrides=overrides, id=i,
                                     ascensions=[a['name'] for a in item['ascendancies']],
                                     strength=item["base_str"], dexterity=item["base_dex"],
                                     intelligence=item["base_int"])
    graph = {}
    for k in allowed:
        n = nodes[k]
        edges = sorted(int(p) for p in set(n["in"] + n["out"]) & allowed)
        kind = next((name for key, name in (('isKeystone', 'Keystone'), ('isNotable', 'Notable'),
                                             ('isJewelSocket', 'Socket'), ('classStartIndex', 'ClassStart'))
                     if n.get(key)), 'Normal')
        graph[k] = dict(edges=edges, x=n['x'], y=n['y'], kind=kind, **passive(n))
    return dict(version="1.0.0", classes=classes, nodes=graph)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("file", type=Path)
    args = parser.parse_args()
    source = args.file.read_bytes()
    if hashlib.sha256(source).hexdigest() != SHA256:
        raise SystemExit("Требуется исходный data.json GGG 1.0.0 с известной контрольной суммой")
    data = build(json.loads(source))
    raw = json.dumps(data, sort_keys=True, separators=(",", ":"), ensure_ascii=False).encode()
    OUTPUT.write_bytes(gzip.compress(raw, compresslevel=9, mtime=0))
    print("Классов", len(data["classes"]), "вершин", len(data["nodes"]))


if __name__ == "__main__":
    main()
