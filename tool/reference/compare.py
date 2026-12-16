"""Локальная сверка снимков MCP с отдельным запуском PoB 0.26.0."""
import argparse
from collections import Counter
import csv
import gzip
import hashlib
import json
import re
import sys
import xml.etree.ElementTree as ET
from pathlib import Path

import rotation

METRICS = ("Life", "Mana", "EnergyShield", "Armour", "Evasion", "CritChance", "Speed", "AverageDamage", "FullDPS")


def check_leech_table(src):
    # Сравниваем всю шкалу, включая уровни с нулевым сопротивлением.
    text = (src / "Data/Misc.lua").read_text()
    curve = re.search(r'data[.]monsterLeechResistanceTable\s*=\s*[{]([^}]*)[}]', text)
    client_path = Path(__file__).parents[2] / "internal/domain/clientmeta/client.json"
    values = json.loads(client_path.read_text())["recoveryRules"]["estimatedResistance"]
    if not curve or len(values) != 100 or list(map(int, re.findall(r"\d+", curve[1]))) != values:
        raise ValueError("Различаются таблицы сопротивления похищению")


def mapping(src):
    text = (src / "Data/Gems.lua").read_text()
    entries = re.findall(
        r'\["([^"]+)"\] = \{\n\s*name = "[^"]+",\n(?:\s*baseTypeName = "[^"]+",\n)?'
        r'\s*gameId = "([^"]+)",\n\s*variantId = "([^"]+)",\n\s*grantedEffectId = "([^"]+)",', text)
    result = {game: (key, variant, effect) for key, game, variant, effect in entries}
    if len(result) != len(entries) or len(result) != text.count('gameId = "'):
        raise ValueError("Неполная или неоднозначная таблица игровых идентификаторов")
    return result


def quest_keys(src):
    # В XML мастерской награды задаются явно. Отключаем предвыбор PoB.
    text = (src / "Data/QuestRewards.lua").read_text()
    for block in text.split("\n\t},"):
        values = dict(re.findall(r'\["(\w+)"\] = "([^"]+)"', block))
        if "Stat" in values and '["useConfig"] = false' not in block:
            yield "quest" + "".join(values[k] for k in ("Description", "Area", "Info"))


def attack_parts():
    # Номер в мастерской учитывает только варианты с уроном. В клиенте
    # первым иногда идёт управляющее действие без собственного удара.
    folder = Path(__file__).parents[2] / "internal/domain/clientmeta"
    attacks = json.loads((folder / "client.json").read_text())["attacks"]
    actions = json.loads((folder / "actions.json").read_text())["actions"]
    lookup = {}
    for key, variants in attacks.items():
        chains = actions.get(key, [])
        if len(chains) != 1:
            continue
        parts = [part["id"] for part in chains[0]["root"].get("parts", [])]
        for index, variant in enumerate(variants, 1):
            effect = variant.get("effect")
            if parts.count(effect) == 1:
                lookup[key, index] = parts.index(effect) + 1
    return lookup


def select_part(gem, effect, parts):
    key = gem.get("gemId")
    entry = next((node for node in gem.findall("StatSetIndex")
                  if node.get("grantedEffect") in (key, effect)), None)
    index = gem.get("statSetIndex", "1") if entry is None else entry.get("index")
    number = parts.get((key, int(index)))
    if number is None:
        return
    if entry is None:
        entry = ET.SubElement(gem, "StatSetIndex")
    entry.set("grantedEffect", effect)
    entry.set("index", str(number))
    gem.set("statSetIndex", str(number))


def branch_ids(classes):
    # Лич и Бездонный лич имеют общий ID в дереве GGG. В этом случае
    # оставляем числовой индекс, иначе PoB отдаёт приоритет первому ID.
    branches = [b for hero in classes.values() for b in hero["branches"] if b.get("name")]
    counts = Counter(b["id"] for b in branches)
    return {b["name"]: b["id"] if counts[b["id"]] == 1 else None for b in branches}


def combat_inputs(config):
    fields = {v.get("name"): v for v in config.findall("Input")}
    def value(key, attr, default):
        return fields[key].get(attr, default) if key in fields else default

    def put(key, attr, text):
        if key not in fields:
            ET.SubElement(config, "Input", name=key, **{attr: text})

    put("companionInPresence", "boolean", value("companionNearby", "boolean", "false"))
    put("purpleFlameStacks", "number", value("purpleFlames", "number", "0"))
    demon = float(value("demonFormLevel", "number", "0")) > 0
    put("inDemonForm", "boolean", str(demon).lower())
    if demon:
        put("demonFormStacks", "number", value("demonflame", "number", "0"))
    mode = value("combatMode", "string", "")
    if mode == "opening" or not mode and not fields.keys() & {
        "hasEnergyShield", "fullEnergyShield", "hitRecently", "initialShield", "incomingInterval",
        "conditionHaveEnergyShield", "conditionFullEnergyShield",
    }:
        # Реальную ёмкость узнаём после первого расчёта в check.lua.
        put("combatMode", "string", "opening")
    else:
        put("conditionHaveEnergyShield", "boolean", value("hasEnergyShield", "boolean", "false"))
        put("conditionFullEnergyShield", "boolean", value("fullEnergyShield", "boolean", "false"))


def adapt(tree, gems, asc, quests, parts):
    # Передаём только параметры персонажа. Пустой URL заставляет PoB пропустить дерево.
    for child in list(tree):
        if child.tag not in ("Build", "Tree", "Items", "Skills", "Config"):
            tree.remove(child)
    info = tree.find("Build")
    info.set("targetVersion", "0_1")
    info.attrib.pop("dataRevision", None)
    for spec in tree.findall("Tree/Spec"):
        spec.set("treeVersion", "1_0")
        for link in spec.findall("URL"):
            spec.remove(link)
        if info.get("ascendClassName") in asc:
            identity = asc[info.get("ascendClassName")]
            if identity:
                spec.set("ascendancyInternalId", identity)
            else:
                spec.attrib.pop("ascendancyInternalId", None)
    for gem in tree.iter("Gem"):
        # SkillsTab ищет вариант по игровому ID. Внутренний ключ Lua
        # может указывать на другой камень, например другую баллисту.
        _, variant, effect = gems[gem.get("gemId")]
        select_part(gem, effect, parts)
        gem.set("variantId", variant)
        gem.set("skillId", effect)
    for group in tree.iter("Skill"):
        group.set("label", "")
    for config in tree.findall("Config/ConfigSet"):
        # Движок по умолчанию берёт уровень цели из области. Внешний
        # планировщик без явного enemyLevel подставляет уровень героя.
        combat_inputs(config)
        area = config.find("Input[@name='areaLevel']")
        level = info.get("level", "1")
        if area is not None:
            level = area.get("number", level)
        for entry in list(config.findall("Input")):
            if entry.get("name") == "enemyLevel":
                level = entry.get("number",level)
            if entry.get("name") in {"enemyLevel", "enemyIsBoss"}:
                config.remove(entry)
        ET.SubElement(config, "Input", name="enemyLevel", number=level)
        ET.SubElement(config, "Input", name="enemyIsBoss", string="None")
        for key in quests:
            ET.SubElement(config, "Input", name=key, boolean="false")
    return tree


def prepare(src, inputs, out):
    if any(out.glob("case*.xml")):
        raise ValueError("Для каждой серии нужна отдельная пустая папка")
    with gzip.open(Path(__file__).parents[2] / "internal/domain/native/tree.json.gz") as stream:
        classes = json.load(stream)["classes"]
    asc = branch_ids(classes)
    check_leech_table(src)
    gems = mapping(src)
    parts = attack_parts()
    quests = list(quest_keys(src))
    names = []
    hashes = {}
    for path in sorted(inputs.glob("*.xml")):
        tree = adapt(ET.parse(path).getroot(), gems, asc, quests, parts)
        tree_path = out / f"case{len(names)}.xml"
        tree_path.write_bytes(ET.tostring(tree, encoding="utf-8"))
        names.append(path.stem)
        hashes[path.stem] = hashlib.sha256(path.read_bytes()).hexdigest()
    if not names:
        raise ValueError("Нет исходных XML")
    (out / "cases.json").write_text(json.dumps(names))
    (out / "hashes.json").write_text(json.dumps(hashes))
    (out / "count").write_text(str(len(names)))
    rotation.prepare(out, inputs, names)


def compare(folder, reports, output, parts=False, seconds=None):
    names = json.loads((folder / "cases.json").read_text())
    records = {}
    rows = {}
    for line in sys.stdin:
        if seconds is not None and line.startswith(("ACTION\t", "EXTRA\t")):
            kind, idx, *data = line.rstrip("\n").split("\t")
            rows[kind, int(idx)] = dict(zip(rotation.FIELDS, map(float, data), strict=True))
        if line.startswith("CASE\t"):
            _, idx, hero, branch, level, allocated, *values = line.rstrip("\n").split("\t")
            records[int(idx)] = (hero, branch, level, allocated, values)
    if len(records) != len(names):
        raise ValueError("Не все сценарии прошли в PoB")
    refs = rotation.references(folder, rows, seconds) if seconds is not None else {}
    writer = csv.writer(output)
    title = "Контроль за интервал" if seconds is not None else "PoB"
    writer.writerow(["Сценарий", "Проверка импорта", "Показатель", "Go", title, "Разница"])
    for idx, name in enumerate(names):
        hero, branch, level, allocated, values = records[idx]
        doc = ET.parse(folder / f"case{idx}.xml")
        info = doc.find("Build")
        nodes = set(filter(None, doc.find("Tree/Spec").get("nodes", "").split(",")))
        passed = (hero == info.get("className") and level == info.get("level")
                  and branch == info.get("ascendClassName", "None")
                  and nodes.issubset(allocated.split(",")))
        stats = json.loads((reports / (name + ".json")).read_text())["stats"]
        for key, value in zip(METRICS, values, strict=True):
            if parts and key == "FullDPS":
                key = "SkillPartDPS"
            current = stats.get(key)
            external = float(value) if value else None
            if seconds is not None and key == "FullDPS":
                if current is not None and stats.get("RotationSeconds") != seconds:
                    raise ValueError(f"{name}: длительность боя в MCP и проверке различается")
                external = refs.get(idx)
            if key in ("FullDPS", "SkillPartDPS") and doc.find("Skills/SkillSet/Skill/Gem") is None:
                external = None
            delta = None if not passed or current is None or external is None else current - external
            writer.writerow([name, "да" if passed else "проверить", key, current, external, delta])


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("command", choices=["prepare", "compare"])
    parser.add_argument("folder", type=Path)
    parser.add_argument("cases", type=Path)
    parser.add_argument("--src", type=Path)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--rotation", type=float, metavar="SECONDS", help="Сопоставить ротацию за заданный интервал")
    mode.add_argument("--parts", action="store_true", help="Сравнить DPS части основного умения")
    args = parser.parse_args()
    if args.command == "prepare":
        prepare(args.src, args.cases, args.folder)
    else:
        compare(args.folder, args.cases, sys.stdout, args.parts, args.rotation)
