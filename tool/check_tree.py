"""Сверяет покрытие и контрольные значения с таблицами GGG. Запуск из корня проекта."""
import argparse
import gzip
import json
from collections import Counter
from pathlib import Path

DOMAIN = Path(__file__).resolve().parents[1] / "internal/domain"
OUTPUT = DOMAIN.parents[1] / "testdata/native/classes.json"


def coverage(rows):
    counts = Counter()
    for node in rows:
        key = "all" if not node["unknown"] else "some" if node["stats"] else "none"
        counts[key] += 1
    return dict(counts)


def example(name, hero, level, rules):
    base = rules["classes"][name]
    life = base["life"] + level * rules["lifePerLevel"] + hero["strength"] * rules["lifePerStrength"]
    mana = base["mana"] + level * rules["manaPerLevel"] + hero["intelligence"] * rules["manaPerIntelligence"]
    return dict(name=name, level=level, life=life, mana=mana, points=level-1)


def generate(tree, rules):
    classes = tree["classes"]
    nodes = tree["nodes"].values()
    return dict(
        tree=tree["version"], client=rules["build"],
        main=coverage(n for n in nodes if not n.get("branch")),
        ascendancies=coverage(n for n in nodes if n.get("branch")),
        overrides=coverage(n for c in classes.values() for n in c["overrides"].values()),
        examples=[example(name, hero, level, rules)
                  for name, hero in classes.items() for level in (1, 100)],
    )


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--write", action="store_true", help="Перезаписать контрольные числа после сверки")
    args = parser.parse_args()
    with gzip.open(DOMAIN / "native/tree.json.gz") as file:
        data = generate(json.load(file), json.loads((DOMAIN / "resource/client.json").read_text()))
    print({k: v for k, v in data.items() if k != "examples"})
    if args.write:
        OUTPUT.write_text(json.dumps(data, indent=2) + "\n")
    elif data != json.loads(OUTPUT.read_text()):
        raise SystemExit("Покрытие или параметры классов изменились. Проверьте обновление данных GGG.")
