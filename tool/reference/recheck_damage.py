"""Повторная проверка обнуления FullDPS на исходных и новых условиях через MCP."""

import math
import xml.etree.ElementTree as ET

from gems import Client
from support_scenarios import report, with_conditions


def scenario(folder, row):
    doc = ET.parse(folder / "xml" / row["XML"]).getroot()
    ids = [gem.get("gemId") for gem in doc.find(".//Skill").findall("Gem")]
    target = ids[-1] if row["Тип"] == "поддержка" else ids[0]
    if ids[0] != row["Умение"] or target != row["ID"]:
        raise ValueError(f"В XML подменено умение или поддержка {ids}")
    return doc


def hidden(client, doc):
    enabled, issues = report(client, doc)
    doc.find(".//Gem").set("enabled", "false")
    disabled, other = report(client, doc)
    if issues != ["unavailable"] or other or enabled != disabled or enabled.get("FullDPS"):
        raise ValueError("Служебное действие изменило результат или нет диагностики")
    return "Служебное действие, показатели совпадают с отключённым камнем"


def frenzy(client, doc):
    for n, dps in [(0, 0), (1, 2.19121875), (3, 7.51275)]:
        with_conditions(doc, {"frenzyCharges": n})
        stats, issues = report(client, doc)
        if issues or not math.isclose(stats["FullDPS"], dps, abs_tol=1e-8):
            raise ValueError(("Потрошение", n, stats.get("FullDPS"), issues))
        if stats["Group1Strikes"] != 3*n or stats["FrenzyChargesSpent"] != n or (not n and stats["RotationManaSpent"]):
            raise ValueError(("Потрошение, расход зарядов и маны", n))
    return "Без зарядов нет ударов и затрат. С одним зарядом три удара, с тремя девять"


def infusion(client, doc, old, ice):
    support = doc.find(".//Skill").findall("Gem")[-1]
    ice.find(".//Skill").append(support)
    stats, issues = report(client, ice)
    if issues or not math.isclose(stats["FullDPS"], float(old["FullDPS"])):
        raise ValueError(("Интенсивность, прежняя пара", stats.get("FullDPS"), issues))
    for enabled, expected in [("true", 20), ("false", 16)]:
        support.set("enabled", enabled)
        stats, issues = report(client, doc)
        if issues or stats.get("HeraldBloodMagnitude") != expected:
            raise ValueError(("Интенсивность, кровотечение", expected, issues))
    return "Урон Вестника льда сохранён. У Вестника крови усилено кровотечение с 16 до 20"


def einhar(client, doc, old):
    support = doc.find(".//Skill").findall("Gem")[-1]
    expected = float(old["FullDPS"])
    for life, enabled, dps in [(351, "true", 0), (350, "true", expected), (351, "false", expected)]:
        support.set("enabled", enabled)
        with_conditions(doc, {"enemyMaxLife": 1000, "enemyCurrentLife": life})
        stats, issues = report(client, doc)
        if issues or not math.isclose(stats["FullDPS"], dps, abs_tol=1e-8):
            raise ValueError(("Ритуал Эйнара", life, enabled, stats.get("FullDPS"), issues))
        if bool(stats.get("EinharDamageBlocked")) != (dps == 0):
            raise ValueError(("Ритуал Эйнара, условие малого здоровья", life, enabled))
    return "На 351 из 1000 здоровья урона нет. При 350 или без поддержки прежний урон восстановлен"


def explain(client, folder, old, rows):
    key = old["ID"]
    row = rows.get(key)
    if not row:
        return None
    if row["Результат"] == "служебная запись" and old["Камень"].startswith("[DNT") and row["Коды"] == "unavailable":
        return hidden(client, scenario(folder, row))
    if key == "Metadata/Items/Gems/SupportGemEinharsBeastrite" and old["Умение"] == row["Умение"]:
        return einhar(client, scenario(folder, row), old)
    if key == "Metadata/Items/Gems/SkillGemEviscerate":
        return frenzy(client, scenario(folder, row))
    if key == "Metadata/Items/Gems/SupportGemInfusion" and old["Умение"].endswith("/SkillGemHeraldOfIce"):
        return infusion(client, scenario(folder, row), old, scenario(folder, rows[old["Умение"]]))
    return None


def recheck(engine, folder, before, after, lost):
    client = Client(str(engine.resolve()))
    try:
        for key in lost:
            why = explain(client, folder, before[key], after)
            if why:
                print(key, why)
            else:
                yield key
    finally:
        client.p.stdin.close()
        client.p.wait(15)
