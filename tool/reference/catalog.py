"""Сверка сценариев MCP с изолированным расчётом Path of Building."""
import argparse
import csv
import gzip
import hashlib
import json
import math
import subprocess
import xml.etree.ElementTree as ET
from collections import Counter
from pathlib import Path

import compare

TOOLS = Path(__file__).resolve().parent
ROOT = TOOLS.parents[1]
METRICS = {
    "FullDPS": "FullDPS", "SkillDPS": "ComparableHitDPS", "AverageDamage": "DamagePerAttempt",
    "ManaCost": "ManaCost", "Rate": "UsesPerSecond", "TriggerRate": "SkillTriggerRate",
    "MinionHit": "ComparableMinionHit", "MinionRate": "MinionAttackRate", "MinionDPS": "MinionUnitDPS",
}


def snapshot(src):
    with gzip.open(ROOT / "internal/domain/native/tree.json.gz") as stream:
        classes = json.load(stream)["classes"]
    return compare.mapping(src), compare.branch_ids(classes), list(compare.quest_keys(src)), compare.attack_parts()


# В этих группах основной эффект включает резерв или ставит тотем.
# Параметры взрыва и отдельное умение снаряда выбираются в PoB по-разному.
HERALDS = {"HeraldOfIcePlayer", "HeraldOfThunderPlayer"}
PROJECTILES = {"DarkEffigyPlayer": "DarkEffigyProjectilePlayer",
               "FlameEffigyPlayer": "FlameEffigyProjectilePlayer"}


def select_hit(group):
    gem = group.find("Gem")
    action = gem.get("skillId")
    if action in HERALDS:
        compare.select_part(gem, action, {(gem.get("gemId"), 1): 2})
    if action in PROJECTILES:
        gem.set("enableGlobal2", "true")
        group.set("mainActiveSkill", "2")
        return PROJECTILES[action]
    return action


def expected(doc, key):
    group = doc.find(".//Skill")
    root = select_hit(group)
    gems = group.findall("Gem")
    target = next(g for g in gems if g.get("gemId") == key)
    return dict(gems=[[g.get("gemId"), g.get("variantId"), int(g.get("level"))] for g in gems],
                root=root, target=target.get("skillId"),
                part=int(gems[0].get("statSetIndex", 1)))


def assign_skeletons(tree):
    count = tree.find(".//ConfigSet/Input[@name='minionCount']")
    root = tree.find(".//Skill/Gem")
    if count is not None and root.get("skillId", "").startswith("SummonSkeletal"):
        root.set("count", count.get("number", "1"))


def assign_pack(tree, stats):
    root = tree.find(".//Skill/Gem")
    if root.get("skillId") not in {"WolfPackPlayer", "HyenaCacklePlayer", "WerewolfPackPlayer"}:
        return
    size = stats.get("Group1CompanionCount", 0)
    if size and (not 1 <= size <= 100 or size != int(size)):
        raise ValueError(f"Недопустимый размер стаи {size}")
    if size:
        root.set("count", str(int(size)))


def prepare(src, folder, out):
    out.mkdir(parents=True, exist_ok=True)
    data = snapshot(src)
    details = json.loads((folder / "details.json").read_bytes())
    cases = {}
    count = 0
    with (folder / "gems.csv").open(encoding="utf-8") as f:
        rows = list(csv.DictReader(f))
    for row in rows:
        key = row["ID"]
        raw = (folder / "xml" / row["XML"]).read_bytes()
        doc = ET.fromstring(raw)
        missing = [g.get("gemId") for g in doc.iter("Gem") if g.get("gemId") not in data[0]]
        case = dict(name=row["Камень"], xml=row["XML"], digest=hashlib.sha256(raw).hexdigest(),
                    kind=row["Тип"], missing=missing)
        cases[key] = case
        if key not in data[0] or missing or row["Результат"] == "нет подходящей группы":
            continue
        tree = compare.adapt(doc, *data)
        assign_skeletons(tree)
        assign_pack(tree, details[key]["stats"])
        case.update(expected(tree, key), index=count)
        (out / f"case{count}.xml").write_bytes(ET.tostring(tree, encoding="utf-8"))
        count += 1
    if len(cases) != 1492 or len(rows) != len(cases) or not count:
        raise ValueError("Ожидалось 1 492 уникальных камня и непустая выборка")
    (out / "cases.json").write_text(json.dumps(cases, ensure_ascii=False))
    (out / "count").write_text(str(count))
    return count


def run(args):
    n = prepare(args.src, args.gems, args.out)
    print("Подготовлено сценариев", n, flush=True)
    with (args.out / "raw.log").open("w") as log:
        # По окончании каждой части LuaJIT освобождает весь контекст PoB.
        for start in range(0, n, 100):
            stop = min(start + 100, n)
            subprocess.run(["bash", TOOLS / "run.sh", args.src, args.out, args.runtime,
                            args.native, "catalog", str(start), str(stop)], stdout=log, check=True)
            print(f"Обработано {stop} из {n}", flush=True)


def load_results(folder):
    results = {}
    with (folder / "raw.log").open() as stream:
        for line in stream:
            if not line.startswith("CATALOG\t"):
                continue
            _, index, encoded = line.split("\t", 2)
            if int(index) in results:
                raise ValueError(f"Дублируется строка PoB {index}")
            results[int(index)] = json.loads(encoded)
    if sorted(results) != list(range(int((folder / "count").read_text()))):
        raise ValueError("Неполный вывод PoB")
    return results


def selection(case, result):
    if case["missing"]:
        return "нет ID в PoB"
    if "index" not in case:
        return "нет группы"
    if "error" in result:
        return "ошибка PoB"
    if case["gems"] != result["gems"]:
        return "замена камня или уровня"
    if case["root"] not in result["effects"]:
        return "нет основного действия"
    if case["root"] != result["main"] or case["part"] != result["part"]:
        return "другая часть"
    if case["target"] not in result["effects"]:
        return "поддержка не действует"
    return "действие выбрано"


def hit_dps_field(result):
    # CalcOffence использует частоту попаданий вместо скорости применения,
    # когда выбранная часть наносит периодические удары.
    return "SingleStreamDPS" if (result.get("HitSpeed") or 0) > 0 else "DirectHitDPS"


def compare_numbers(ours, other):
    for key, field in METRICS.items():
        a, b = ours.get(field), other.get(key)
        if a is None or b is None:
            continue
        if not math.isfinite(a) or not math.isfinite(b):
            raise ValueError(f"Некорректное значение {key}")
        if not math.isclose(a, b, rel_tol=0.001, abs_tol=0.00001):
            yield key


def basis(stats, result):
    if stats.get("CompanionGroup") and result.get("FullDPS") == 0 and not result.get("sources") and result.get("MinionHit") is None:
        return "в PoB нет источника урона спутника"
    if "PackSteadyHitDPS" in stats and result.get("MinionDPS") is not None:
        return "стая за время боя и непрерывные атаки"
    if "Group1Mortar1SteadyHitDPS" in stats:
        return "установка с запалом и непрерывная стрельба"
    if "LunarBlessingColdPct" in stats:
        return "временное благословение и непрерывные лучи"
    if "Group1WolfPackleaderDashAttackStrikes" in stats:
        return "действия волка и обычная атака"
    if "HandMarkMagnitude" in stats:
        return "метка после попадания и постоянная метка"
    return ""


def row_for(key, case, entry, result):
    state = selection(case, result)
    stats = entry["stats"]
    field = hit_dps_field(result)
    s = dict(stats, ComparableHitDPS=stats.get(field),
             ComparableMinionHit=stats.get("MinionHitAfterDefence", stats.get("MinionAverageDamage")))
    row = {"ID": key, "Камень": case["name"], "Тип": case["kind"], "XML": case["xml"],
           "Выбор": state, "Ожидалось": case.get("root", ""), "Получено": result.get("main", ""),
           "Источник DPS попаданий": field, "PoB HitSpeed": result.get("HitSpeed", ""),
           "Go AverageDamage": s.get("AverageDamage", ""), "Go SkillPartDPS": s.get("SkillPartDPS", ""),
           "Go DirectHitDPS": s.get("DirectHitDPS", ""), "Go SingleStreamDPS": s.get("SingleStreamDPS", ""),
           "Go MinionAverageDamage": stats.get("MinionAverageDamage", ""),
           "Основание сравнения FullDPS": basis(stats, result) if state == "действие выбрано" else "",
           "Go PackSteadyHitDPS": stats.get("PackSteadyHitDPS", ""),
           "Go MortarSteadyHitDPS": stats.get("Group1Mortar1SteadyHitDPS", ""),
           "PoB MortarHitDPS": result.get("MortarHitDPS", ""),
           "Go CritChance": stats.get("CritChance", ""),
           "PoB CritChance": result.get("CritChance", ""),
           "Причина": result.get("error", ", ".join(case["missing"])),
           "Источники PoB": json.dumps(result.get("sources", []), ensure_ascii=False),
           "Ограничения": " | ".join(x["message"] for x in entry["issues"])}
    if "MinionDPS" in s and "MinionUnitDPS" not in s and s.get("MinionCount"):
        s = dict(s, MinionUnitDPS=s["MinionDPS"] / s["MinionCount"])
    for metric, field in METRICS.items():
        row["Go " + field] = s.get(field, "")
        row["PoB " + metric] = result.get(metric, "")
    row["Различия"] = " ".join(compare_numbers(s, result)) if state == "действие выбрано" else ""
    return row


def verify_choices(rows):
    # Обе баллисты и клич ранее заменялись при передаче ключа Lua.
    checks = {"HeraldOfIce": "HeraldOfIcePlayer", "HeraldOfThunder": "HeraldOfThunderPlayer",
              "DarkEffigy": PROJECTILES["DarkEffigyPlayer"], "FlameEffigy": PROJECTILES["FlameEffigyPlayer"],
              "InfernalCry": "InfernalCryPlayer", "ArtilleryBallista": "SiegeBallistaPlayer",
              "RipwireBallista": "ArtilleryBallistaPlayer", "SkeletalFrostMage": "SummonSkeletalFrostMagesPlayer"}
    by_id = {r["ID"].split("/SkillGem")[-1]: r for r in rows}
    for key, action in checks.items():
        row = by_id[key]
        if (action in HERALDS or action in PROJECTILES.values()) and not row.get("PoB AverageDamage"):
            raise ValueError(f"{key} — выбрана часть без урона")
        if row["Получено"] != action or row["Выбор"] != "действие выбрано":
            raise ValueError(f"{key} — импортировано другое действие")


def counts(rows):
    states = Counter(r["Выбор"] for r in rows)
    changes = Counter(k for r in rows for k in r["Различия"].split())
    matched = [r for r in rows if r["Выбор"] == "действие выбрано"]
    shared = {k: sum(r["Go " + v] not in ("", None) and r["PoB " + k] not in ("", None) for r in matched)
              for k, v in METRICS.items()}
    reasons = Counter(r["Основание сравнения FullDPS"] for r in matched if r.get("Основание сравнения FullDPS"))
    return {"выбор": states, "отдельные условия FullDPS": reasons, "сопоставлено показателей": shared, "различия показателей": changes}


def report(gems, folder):
    cases = json.loads((folder / "cases.json").read_bytes())
    ours = json.loads((gems / "details.json").read_bytes())
    if len(cases) != 1492 or cases.keys() != ours.keys():
        raise ValueError("Состав каталога изменился")
    results = load_results(folder)
    rows = []
    for key, case in cases.items():
        data = (gems / "xml" / case["xml"]).read_bytes()
        if hashlib.sha256(data).hexdigest() != case["digest"]:
            raise ValueError(f"Изменилась сборка {key}")
        rows.append(row_for(key, case, ours[key], results.get(case.get("index"), {})))
    with (folder / "comparison.csv").open("w", newline="", encoding="utf-8-sig") as file:
        writer = csv.DictWriter(file, fieldnames=rows[0].keys())
        writer.writeheader()
        writer.writerows(rows)
    summary = counts(rows)
    text = json.dumps(summary, ensure_ascii=False, indent=2)
    (folder / "summary.json").write_text(text + "\n")
    print(text)
    verify_choices(rows)
    if not summary["выбор"]["действие выбрано"] or summary["выбор"]["ошибка PoB"]:
        raise ValueError("Проверьте журнал запуска PoB")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    for key in ("gems", "out"):
        parser.add_argument(key, type=Path)
    for key in ("src", "runtime", "native"):
        parser.add_argument("--" + key, type=Path)
    args = parser.parse_args()
    if args.src:
        run(args)
    report(args.gems, args.out)
