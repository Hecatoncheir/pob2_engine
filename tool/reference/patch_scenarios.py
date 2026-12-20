"""Парные проверки механик патча 1.0.0c на сценариях из gems.py."""

import argparse
import csv
import json
import math
import xml.etree.ElementTree as ET
from pathlib import Path

from gems import Client, add, extra_skill
from support_scenarios import report, with_conditions
from conditional_scenarios import verify_conditional

# Условия до и после меняют только указанное событие. Для вихря исходный
# снаряд поглощается, поэтому копирование может уменьшить урон по одной цели.
PAIRS = {
    "KineticOverload": ("kineticTargetAngle", 31, 30, "KineticBlasts", 8),
    "WhispersOfTheDamned": ("warcryPower", 0, 30, "WhispersEmpowered", 6),
    "MountedCharge": ("mountedObstacle", False, True, "MountedBannersPlaced", 1),
    "AscendancyRedbladeForge": ("objectStrikeRate", 0, 2, "Group1RedbladeForgeFlarePlayerTriggers", 11),
    "PerfectDraw": ("perfectTiming", False, True, "Group1PerfectDrawSlashPlayerTriggers", 4),
    "BlazingVortex": ("aimVortex", False, True, "VortexRings", 3),
    "RagingSpirits": ("fireboltHits", 0, 3, "RagingSpiritsSummoned", 9),
    "BrinerotConduit": ("objectStrikeRate", 0, 1, "Group1BrinerotLivingLightningZapPlayerTriggers", 25),
    "Eviscerate": ("frenzyCharges", 0, 1, "Group1Strikes", 3),
    "TempestOfTheMutewind": ("slamEventRate", 0, 1, "Group1MutewindTempestSnowballPlayerTriggers", 8),
    "TornadoShot": ("aimVortex", False, True, "VortexRings", 6),
}


def isolate_tempest(doc):
    skills = doc.find(".//SkillSet")
    config = doc.find(".//ConfigSet")
    for group in skills.findall("Skill")[1:]:
        skills.remove(group)
    for field in config.findall("Input[@name='objectProjectileGroup']"):
        config.remove(field)


def prepare(doc, key):
    # Прочность общая для обеих реакций. Изолируем один источник контакта.
    if key == "AscendancyRedbladeForge":
        with_conditions(doc, {"slamEventRate": 0})
    if key in {"BrinerotConduit", "TempestOfTheMutewind"}:
        with_conditions(doc, {"objectProjectileRate": 0})
    if key == "TempestOfTheMutewind":
        isolate_tempest(doc)
    if key in ("BlazingVortex", "TornadoShot"):
        extra_skill(doc, "Metadata/Items/Gem/SkillGemPoisonBurstArrow")
    if key == "RagingSpirits":
        if len(doc.findall(".//Skill")) == 1:
            extra_skill(doc, "Metadata/Items/Gem/SkillGemFireball")
        with_conditions(doc, {"fireInfusions": 1})
    if key == "WhispersOfTheDamned":
        items = doc.find("Items")
        ET.SubElement(items, "Item", id="10").text = "Vampiric Longsword"
        ET.SubElement(items.find("ItemSet"), "Slot", name="Weapon 1", itemId="10")
        extra_skill(doc, "Metadata/Items/Gems/SkillGemPerforate")


def measure(client, doc, key, field, value):
    with_conditions(doc, {field: value})
    stats, issues = report(client, doc)
    if set(issues) - {"unsupported"}:
        raise ValueError((key, issues))
    if not all(map(math.isfinite, stats.values())):
        raise ValueError(f"{key} — неконечное значение")
    return stats, issues


def verify(client, doc, key):
    field, off, on, metric, expected = PAIRS[key]
    prepare(doc, key)
    before, _ = measure(client, doc, key, field, off)
    after, issues = measure(client, doc, key, field, on)
    if after.get(metric) != expected:
        raise ValueError((key, metric, after.get(metric), expected))
    old, new = before.get("FullDPS", 0), after.get("FullDPS", 0)
    if new <= 0 or math.isclose(new, old):
        raise ValueError((key, old, new))
    if field != "aimVortex" and new < old:
        raise ValueError((key, "Ожидался рост урона", old, new))
    if key in {"BlazingVortex", "TornadoShot"}:
        verify_vortex(client, doc, key, after)
    if key in {"AscendancyRedbladeForge", "BrinerotConduit", "TempestOfTheMutewind"}:
        verify_weapons(client, doc, key)
    if key == "RagingSpirits":
        verify_spirits(client, doc, key)
    if key == "MountedCharge":
        verify_ride(client, doc)
    if key == "KineticOverload":
        verify_kinetic(client, doc, before, after)
    if key == "WhispersOfTheDamned":
        verify_whispers(client, doc)
        loss = after["WhispersLifeLostPerOtherTarget"]
        if loss <= 0 or not math.isclose(2 * loss, after["WhispersLifeLostTotal"]):
            raise ValueError("Нарушена передача потери здоровья двум другим целям")
    return [key, field, off, on, metric, expected, old, new, " ".join(sorted(set(issues)))]



def verify_spirits(client, doc, key):
    # Убираем «Огненный шар» героя, чтобы проверить только внешний призыв.
    skills = doc.find(".//SkillSet")
    skills.remove(skills.findall("Skill")[-1])
    with_conditions(doc, {"rotationSeconds": 4, "ragingMetaCastRate": 1, "enemyAilmentThreshold": 100})
    low, _ = measure(client, doc, key, "ragingMetaRadius", 1.49)
    area, _ = measure(client, doc, key, "ragingMetaRadius", 1.5)
    both, _ = measure(client, doc, key, "ragingMetaProjectileHits", 6)
    if low.get("RagingMetaSummoned", 0) or area.get("RagingMetaSummoned") != 4:
        raise ValueError("Нарушена граница радиуса призыва 1,5 м")
    if both.get("RagingMetaSummoned") != 8 or both.get("RotationManaSpent", 0):
        raise ValueError("У области и снарядов должен быть общий предел без расхода маны героя")
    if not both.get("RagingSpiritIgniteDPS", 0) > area.get("RagingSpiritIgniteDPS", 0) > 0:
        raise ValueError("Поджог должен учитывать атаки призванных духов")

    verify_spirit_distance(client, doc, key)


def verify_spirit_distance(client, doc, key):
    with_conditions(doc, {"ragingMetaProjectileHits": 0})
    for distance, hits in ((0, 7), (5.7, 3), (23.7, 0)):
        stats, _ = measure(client, doc, key, "ragingDistance", distance)
        if stats.get("RagingSpiritAttacks", 0) != hits:
            raise ValueError((key, distance, hits, stats.get("RagingSpiritAttacks")))
    with_conditions(doc, {"ragingDistance": 0, "ragingMetaRadius": 3, "ragingMetaCastRate": 2})
    for replace, count, hits in ((False, 10, 30), (True, 16, 28)):
        stats, _ = measure(client, doc, key, "ragingReplaceOldest", replace)
        if stats.get("RagingSpiritsSummoned") != count or stats.get("RagingSpiritAttacks") != hits:
            raise ValueError((key, replace, count, hits))
        if stats.get("RagingSpiritsPeak") != 10 or stats.get("RagingSpiritsReplaced", 0) != count - 10:
            raise ValueError("Нарушена замена старейшего духа на пределе")


def elapsed(client, doc, seconds):
    with_conditions(doc, {"rotationSeconds": seconds})
    stats, issues = report(client, doc)
    if issues or not all(map(math.isfinite, stats.values())):
        raise ValueError((seconds, issues))
    return stats


def verify_weapons(client, doc, key):
    # Отзыв на границе контакта прекращает новые срабатывания.
    with_conditions(doc, {"objectRecallSeconds": 0.5})
    recall = elapsed(client, doc, 4)
    if recall["ThrownRecalls"] != 1 or recall["FullDPS"] != 0:
        raise ValueError((key, "Новый контакт после отзыва"))
    with_conditions(doc, {"objectRecallSeconds": 0})
    if key == "TempestOfTheMutewind":
        verify_tempest_spell(client, ET.fromstring(ET.tostring(doc)))
        verify_tempest(client, doc)
        return
    if key == "BrinerotConduit":
        with_conditions(doc, {"objectProjectileRate": 2, "nearbyEnemies": 9})
        group = elapsed(client, doc, 4)
        with_conditions(doc, {"nearbyEnemies": 0})
        single = elapsed(client, doc, 4)
        if group["ConduitChainHits"] != 51 or single["FullDPS"] != group["FullDPS"]:
            raise ValueError("Цепи по соседним врагам не должны усиливать урон по первой цели")
        return
    single = elapsed(client, doc, 4)
    items = doc.find("Items")
    ET.SubElement(items, "Item", id="10").text = "Wooden Club"
    ET.SubElement(items.find("ItemSet"), "Slot", name="Weapon 2", itemId="10")
    dual = elapsed(client, doc, 4)
    if not math.isclose(dual["FullHitDPS"], 1.4 * single["FullHitDPS"]):
        raise ValueError("Каждая из двух одинаковых булав должна давать 70% урона")


def verify_tempest_spell(client, doc):
    extra_skill(doc, "Metadata/Items/Gem/SkillGemFireball")
    with_conditions(doc, {"objectProjectileGroup": 2, "slamEventRate": 0, "objectProjectileRate": 0})
    disabled = elapsed(client, doc, 4)
    config = doc.find(".//ConfigSet")
    config.remove(config.find("Input[@name='objectProjectileRate']"))
    casts = elapsed(client, doc, 4)
    if disabled.get("MutewindDurabilityUsed") or casts["Group2Uses"] != 2 or casts["MutewindProjectiles"] != 2:
        raise ValueError("Копия должна следовать завершённому применению, если частота не задана")
    if casts["RotationManaSpent"] != disabled["RotationManaSpent"]:
        raise ValueError("Копия не должна повторно расходовать ману")
    with_conditions(doc, {"objectProjectileRate": 1})
    costs = set()
    for distance, direct, blast in ((6, 3, 3), (6.01, 0, 3), (7, 0, 3), (7.01, 0, 0)):
        with_conditions(doc, {"mutewindCopyDistance": distance})
        stats = elapsed(client, doc, 4)
        costs.add((stats["Group2Uses"], stats["RotationManaSpent"]))
        if stats.get("Group1MutewindProjectileCopyStrikes", 0) != direct:
            raise ValueError(f"Неверная дальность копии огненного шара на {distance} м")
        if stats.get("Group1MutewindTempestSnowballPlayerStrikes", 0) != blast:
            raise ValueError(f"Неверная дальность взрыва льда на {distance} м")
    if len(costs) != 1:
        raise ValueError("Дальность копии меняет число применений чар или расход маны")


def verify_tempest(client, doc):
    doc.find(".//Item[@id='2']").text = "Shortbow"
    with_conditions(doc, {"objectProjectileRate": 1, "slamEventRate": 0})
    absent, issues = report(client, doc)
    if "missing" not in issues or any(absent.get(key, 0) for key in (
            "MutewindDurabilityUsed", "Group1MutewindProjectileCopyTriggers", "Group1MutewindTempestSnowballPlayerTriggers")):
        raise ValueError("Урон копии назначен без источника")
    extra_skill(doc, "Metadata/Items/Gem/SkillGemPoisonBurstArrow")
    auto = elapsed(client, doc, 4)
    if auto.get("MutewindCopySourceGroup") != 2:
        raise ValueError("Не определена единственная группа с подходящим снарядом")
    with_conditions(doc, {"objectProjectileGroup": 2})
    base = elapsed(client, doc, 4)
    if not math.isclose(auto["FullDPS"], base["FullDPS"]):
        raise ValueError("Явный и автоматический выбор источника дают разный урон")
    doc.find(".//Gem").set("quality", "20")
    quality = elapsed(client, doc, 4)
    if quality["Group1MutewindProjectileCopyTriggers"] != 3 or quality["FullDPS"] <= base["FullDPS"]:
        raise ValueError("Нарушена передача урона снаряда или прибавка холода")
    if quality["Group2Uses"] != 0 or quality["RotationManaSpent"] != base["RotationManaSpent"]:
        raise ValueError("Внешние копии не требуют выстрела из брошенного лука")


def verify_ride(client, doc):
    with_conditions(doc, {"supportChannelSeconds": 3, "mountedObstacle": False, "mountedTargetDistance": 4})
    straight = elapsed(client, doc, 10)
    with_conditions(doc, {"mountedTurnDistance": 8})
    back = elapsed(client, doc, 10)
    if straight["MountedContacts"] != 1 or back["MountedContacts"] != 2:
        raise ValueError("Удар на обратном пути требует повторного входа в область")
    if not math.isclose(back["FullDPS"], 2 * straight["FullDPS"]) or back["RotationManaSpent"] != 21:
        raise ValueError("Повторное столкновение меняет число ударов, расход один за поездку")
    if back["MountedAllyAuraSeconds"] <= straight["MountedAllyAuraSeconds"]:
        raise ValueError("Не учтено действие знамени у союзника после остановки")
    with_conditions(doc, {"initialGlory": 99})
    if elapsed(client, doc, 10).get("MountedBannersPlaced", 0):
        raise ValueError("Без полной славы установлено знамя")


def verify_vortex(client, doc, key, single):
    fire = key == "BlazingVortex"
    with_conditions(doc, {"vortexPathCount": 3})
    chain = elapsed(client, doc, 10)
    if chain["VortexRings"] != (9 if fire else 6) or chain["VortexProjectiles"] != (45 if fire else 18):
        raise ValueError("Нарушена повторная передача копий между вихрями")
    if chain["VortexShotsAtTarget"] != single["VortexShotsAtTarget"]:
        raise ValueError("Копии из кольца не должны все поражать основную цель")
    with_conditions(doc, {"vortexCopyDistance": 6})
    edge = elapsed(client, doc, 10)
    with_conditions(doc, {"vortexCopyDistance": 6.01})
    far = elapsed(client, doc, 10)
    if edge["FullHitDPS"] <= far["FullHitDPS"] or far["VortexOutOfRange"] != chain["VortexShotsAtTarget"]:
        raise ValueError("Неверная граница дальности копии")
    with_conditions(doc, {"aimVortex": False, "vortexCopyDistance": 0, "vortexPathCount": 1,
                          "vortexProjectilesPerSecond": 2, "vortexProjectileGroup": 2})
    external = elapsed(client, doc, 10)
    with_conditions(doc, {"vortexProjectileGroup": 1})
    missing, issues = report(client, doc)
    if "missing" not in issues or missing["FullHitDPS"] >= external["FullHitDPS"]:
        raise ValueError("Без подходящей атаки нельзя приписывать урон внешним снарядам")
    for field in ("RotationManaSpent", "Group2Uses", "VortexExternalAbsorbed"):
        if external[field] != missing[field]:
            raise ValueError(("Источник изменил расход или число выстрелов", field))


def verify_kinetic(client, doc, before, after):
    if before.get("EnemyLightStuns", 0) or before.get("Group1Strikes", 0):
        raise ValueError("За пределами конуса возникло попадание")
    if after["Group1Strikes"] != 8 or after["KineticLightStuns"] != 8:
        raise ValueError("На границе конуса нужна одна волна с оглушением за удержание")
    with_conditions(doc, {"enemyPower": 20})
    extra_skill(doc, "Metadata/Items/Gems/SkillGemCastOnMeleeStun")
    group = doc.findall(".//Skill")[-1]
    group.find("Gem").set("level", "8")
    add(group, {"id": "Metadata/Items/Gem/SkillGemFireball", "levels": [10]})
    low, high = elapsed(client, doc, 3.4), elapsed(client, doc, 3.5)
    if low["TriggerEnergyGained"] != 80 or low.get("TriggeredCasts", 0):
        raise ValueError("Чары сработали до третьего лёгкого оглушения")
    if high["TriggerEnergyGained"] != 120 or high["TriggeredCasts"] != 1 or high["RotationManaSpent"] != 35:
        raise ValueError("Проверьте порог энергии и расход маны вложенных чар")
    with_conditions(doc, {"enemyHeavyStunThreshold": 1})
    heavy = elapsed(client, doc, 3.5)
    if heavy["TriggerEnergyGained"] != 600 or heavy.get("KineticLightStuns", 0):
        raise ValueError("Тяжёлое оглушение должно заменять лёгкое")
    with_conditions(doc, {"meleeHeavyStunsPerSecond": 0})
    if elapsed(client, doc, 3.5).get("TriggerEnergyGained", 0):
        raise ValueError("Явное нулевое значение частоты оглушений проигнорировано")


def verify_whispers(client, doc):
    gem = doc.find(".//Gem")
    base = elapsed(client, doc, 10)
    gem.set("quality", "20")
    quality = elapsed(client, doc, 10)
    if quality["WhispersGainPct"] - base["WhispersGainPct"] != 10 or quality["FullDPS"] <= base["FullDPS"]:
        raise ValueError("Качество клича должно увеличивать дополнительный урон хаосом")
    gem.set("quality", "0")
    skills = doc.find(".//SkillSet")
    skills.remove(skills.findall("Skill")[-1])
    extra_skill(doc, "Metadata/Items/Gems/SkillGemContagion")
    full = elapsed(client, doc, 10)
    if full.get("WhispersHitLifeLostPerOtherTarget", 0) or not math.isclose(
        full["WhispersDotLifeLostPerOtherTarget"], full["FullDotDPS"] * 10 * 0.175
    ):
        raise ValueError("Инфекция должна передавать только постепенный урон хаосом")
    with_conditions(doc, {"whispersLinkedLife": 5})
    linked = elapsed(client, doc, 10)
    if linked["WhispersLinkedDeaths"] != 2 or linked["WhispersLifeLostTotal"] != 10:
        raise ValueError("Потери превысили здоровье связанных целей")
    with_conditions(doc, {"whispersLinkedLife": 200, "enemyFinalLife": 15})
    primary = elapsed(client, doc, 10)
    if not math.isclose(primary["WhispersLifeLostTotal"], 2 * 15 * 0.175):
        raise ValueError("Передача продолжилась после гибели основной цели")
    if linked["FullDPS"] != full["FullDPS"] or primary["FullDPS"] != full["FullDPS"]:
        raise ValueError("Потеря здоровья соседей изменила урон по основной цели")


def verify_agony(client, doc):
    extra_skill(doc, "Metadata/Items/Gem/SkillGemFireball")
    before = elapsed(client, doc, 10)
    after = elapsed(client, doc, 13)
    if before["AgonyLifeLoss"] != 0 or before["AgonyPending"] <= 0:
        raise ValueError("Преждевременная потеря здоровья")
    if after["AgonyLifeLoss"] < before["AgonyPending"] or after["AgonyPending"] != 0:
        raise ValueError("Накопленные попадания не списаны")
    if not math.isclose(after["AgonyLastRelease"], 12.7) or after["Group1DPS"] != 0:
        raise ValueError("Неверное время окончания или повторный учёт удара")


def verify_block(client, doc):
    before = elapsed(client, doc, 1.49)
    after = elapsed(client, doc, 1.5)
    if before["TriggerEnergyGained"] != 63.5 or before["TriggerActivations"] != 0:
        raise ValueError("Проклятие сработало до третьего блока")
    if after["TriggerEnergyCapacity"] != 70 or after["TriggeredCasts"] != 1:
        raise ValueError("Проверить порог и расход энергии при блоке")
    on = elapsed(client, doc, 4)
    with_conditions(doc, {"blockRate": 0})
    off = elapsed(client, doc, 4)
    if on["FlammabilityPlayerFirstActive"] != 3 or on["FlammabilityPlayerActiveSeconds"] != 1:
        raise ValueError("Проверить задержку проклятия после третьего блока")
    if on["FullDPS"] <= off["FullDPS"] or on["RotationManaSpent"] <= off["RotationManaSpent"]:
        raise ValueError("Проверить расход маны и сопротивление цели при блоке")


TIMED = {"AscendancyInevitableAgony": verify_agony, "CastCurseOnBlock": verify_block}


def verify_sword_returns(client, files):
    path = Path(__file__).resolve().parents[2] / "testdata/native/sword_returns.json"
    cases = json.loads(path.read_text(encoding="utf-8"))
    for case in cases["cases"]:
        doc = ET.parse(files[case["gem"]]).getroot()
        with_conditions(doc, {"hitChance": 100, "critChance": 0, **case["config"]})
        stats = elapsed(client, doc, 10)
        for key, expected in case["expected"].items():
            if not math.isclose(stats[key], expected, abs_tol=1e-8):
                raise ValueError((case["gem"], key, expected, stats[key]))
    print(f"Проверено сценариев мечей и возврата снарядов — {len(cases['cases'])}")


def verify_catalog(client, folder, rows, checked):
    files = {}
    with (folder / "gems.csv").open(encoding="utf-8-sig", newline="") as src:
        for row in csv.DictReader(src):
            files[row["ID"].split("/")[-1]] = folder / "xml" / row["XML"]
            key = row["ID"].split("/SkillGem")[-1]
            if key not in PAIRS and key not in TIMED:
                continue
            doc = ET.parse(folder / "xml" / row["XML"]).getroot()
            if doc.find(".//Gem").get("gemId") != row["ID"]:
                raise ValueError(f"В XML другой камень — {key}")
            if key in TIMED:
                TIMED[key](client, doc)
                checked.add(key)
            else:
                rows.append(verify(client, doc, key))
    return files


def run(engine, folder):
    client = Client(str(engine.resolve()))
    rows = []
    checked = set()
    try:
        files = verify_catalog(client, folder, rows, checked)
        verify_conditional(client, files)
        verify_sword_returns(client, files)
        if checked != TIMED.keys():
            raise ValueError("Нет проверок отложенной потери здоровья или проклятия при блоке")
        if {r[0] for r in rows} != PAIRS.keys() or len(rows) != len(PAIRS):
            raise ValueError("Проверены не все приоритетные механики")
        with (folder / "patch.csv").open("w", encoding="utf-8", newline="") as out:
            writer = csv.writer(out, lineterminator="\n")
            writer.writerow(["Умение", "Условие", "Было", "Стало", "Показатель", "Ожидание", "FullDPS до", "FullDPS после", "Коды"])
            writer.writerows(rows)
        print(f"Проверено пар патча — {len(rows)}")
    finally:
        client.p.stdin.close()
        client.p.wait(12)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("engine", type=Path)
    parser.add_argument("folder", type=Path)
    args = parser.parse_args()
    run(args.engine, args.folder)
