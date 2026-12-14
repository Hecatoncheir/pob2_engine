"""Локальная сверка снимков MCP с отдельным запуском PoB 0.26.0."""
import argparse
import csv
import gzip
import json
import re
import sys
import xml.etree.ElementTree as ET
from pathlib import Path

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
    return {game: (key, variant, effect) for key, game, variant, effect in entries}


def quest_keys(src):
    # В XML мастерской награды задаются явно. Отключаем предвыбор PoB.
    text = (src / "Data/QuestRewards.lua").read_text()
    for block in text.split("\n\t},"):
        values = dict(re.findall(r'\["(\w+)"\] = "([^"]+)"', block))
        if "Stat" in values and '["useConfig"] = false' not in block:
            yield "quest" + "".join(values[k] for k in ("Description", "Area", "Info"))


def adapt(tree, gems, asc, quests):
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
            spec.set("ascendancyInternalId", asc[info.get("ascendClassName")])
    for gem in tree.iter("Gem"):
        key, variant, effect = gems[gem.get("gemId")]
        gem.set("gemId", key)
        gem.set("variantId", variant)
        gem.set("skillId", effect)
    for group in tree.iter("Skill"):
        group.set("label", "")
    for config in tree.findall("Config/ConfigSet"):
        level = info.get("level","1")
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
    asc = {b["name"]: b["id"] for v in classes.values() for b in v["branches"] if b.get("name")}
    check_leech_table(src)
    gems = mapping(src)
    quests = list(quest_keys(src))
    names = []
    for path in sorted(inputs.glob("*.xml")):
        tree = adapt(ET.parse(path).getroot(), gems, asc, quests)
        tree_path = out / f"case{len(names)}.xml"
        tree_path.write_bytes(ET.tostring(tree, encoding="utf-8"))
        names.append(path.stem)
    if not names:
        raise ValueError("Нет исходных XML")
    (out / "cases.json").write_text(json.dumps(names))
    (out / "count").write_text(str(len(names)))


def compare(folder, reports, output):
    names = json.loads((folder / "cases.json").read_text())
    records = {}
    for line in sys.stdin:
        if line.startswith("CASE\t"):
            _, idx, hero, branch, level, allocated, *values = line.rstrip("\n").split("\t")
            records[int(idx)] = (hero, branch, level, allocated, values)
    if len(records) != len(names):
        raise ValueError("Не все сценарии прошли в PoB")
    writer = csv.writer(output)
    writer.writerow(["Сценарий", "Проверка импорта", "Показатель", "Go", "PoB", "Разница"])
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
            current = stats.get(key)
            external = float(value) if value else None
            if key == "FullDPS" and doc.find("Skills/SkillSet/Skill/Gem") is None:
                external = None
            delta = None if not passed or current is None or external is None else current - external
            writer.writerow([name, "да" if passed else "проверить", key, current, external, delta])


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("command", choices=["prepare", "compare"])
    parser.add_argument("folder", type=Path)
    parser.add_argument("cases", type=Path)
    parser.add_argument("--src", type=Path)
    args = parser.parse_args()
    if args.command == "prepare":
        prepare(args.src, args.cases, args.folder)
    else:
        compare(args.folder, args.cases, sys.stdout)
