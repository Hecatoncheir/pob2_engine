"""Проверки границ срабатывания поддержек через MCP на сборках каталога."""

import json
import math
from pathlib import Path
import xml.etree.ElementTree as ET

from gems import extra_skill
from support_scenarios import report, with_conditions


def measure(client, doc, **conditions):
    with_conditions(doc, conditions)
    stats, issues = report(client, doc)
    if issues or not all(map(math.isfinite, stats.values())):
        raise ValueError((conditions, issues))
    return stats


def expect(stats, **expected):
    for key, value in expected.items():
        actual = stats.get(key, 0)
        if not math.isclose(value, actual, abs_tol=1e-7):
            raise ValueError((key, value, actual))


def frozen(client, doc):
    before = measure(client, doc, baseKills=3, enemyFrozen=False, corpseLife=10)
    expect(before, FrozenVortexDPS=0)
    edge = measure(client, doc, enemyFrozen=True, supportKillDistance=1.6)
    expect(edge, Group1TriggeredFrozenVortexPlayerTriggers=3, FrozenVortexOverkill=234.825)
    # Три области по три секунды, последнюю обрезает конец боя.
    expect(edge, FrozenVortexDPS=19.25565, FullDPS=before["FullDPS"] + 19.25565)
    outside = measure(client, doc, supportKillDistance=1.61)
    expect(outside, FullDPS=before["FullDPS"], FrozenVortexDPS=0)
    low = measure(client, doc, supportKillDistance=0, lifeBeforeShatter=10000)
    expect(low, FullDPS=before["FullDPS"], FrozenVortexDPS=0)


def plague(client, doc, support):
    doc.find(".//Skill").append(support)
    before = measure(client, doc, baseKills=0, corpseLife=10, enemyArmour=0)
    expect(before, PlagueStored=0)
    near = measure(client, doc, baseKills=3)
    # При первом убийстве яд ещё не нанёс урон. У двух следующих врагов
    # с 10 здоровья предел составляет по 2 единицы.
    expect(near, PlagueStored=4, Group1PlagueBurstPlayerTriggers=2,
           PlagueBurstRadius=1.8 * math.sqrt(2), Group1PlagueBurstPlayerStrikes=2)
    far = measure(client, doc, supportKillDistance=2.55)
    expect(far, PlagueStored=4, Group1PlagueBurstPlayerStrikes=0,
           FullDPS=near["FullDPS"] - 0.42)


def wave(client, doc):
    before = measure(client, doc, playerStunsPerSecond=0)
    expect(before, WindWaveTriggers=0)
    for distance, count, total in ((0, 10, 18000), (2, 10, 1200), (2.01, 0, 0)):
        stats = measure(client, doc, playerStunsPerSecond=1, enemyDistance=distance)
        expect(stats, WindWaveTriggers=10, WindWaveKnockbacks=count,
               WindWaveKnockbackDistance=total, FullDPS=before["FullDPS"])


def with_ward(path, ward):
    doc = ET.parse(path).getroot()
    boots = ET.SubElement(doc.find("Items"), "Item", id="9")
    boots.text = f"Runemastered Studded Boots\nWard: {ward}"
    ET.SubElement(doc.find(".//ItemSet"), "Slot", name="Boots", itemId="9")
    return doc


def runes(client, path, blades):
    for ward in (17, 18, 100):
        doc = with_ward(path, ward)
        stats = measure(client, doc, enemyHeavyStunThreshold=1,
                        enemyBrokenArmour=True, enemyArmour=100)
        expect(stats, MaxRunicWard=ward)
        if blades:
            n = int(ward >= 18)
            expect(stats, ArmourBreakConsumed=n, SkillWardSpent=18*n,
                   RuneforgedProjectiles=7*n, Group1TriggeredRuneforgedBladesPlayerStrikes=0)
        else:
            n = {17: 0, 18: 1, 100: 8}[ward]
            expect(stats, SkillWardSpent=18*n, Group1ConcussiveRunesPlayerStrikes=n,
                   Group1ConcussiveRunesPlayerWardCost=18)


def nova(client, doc):
    prefix = "Group1TriggeredBloodNovaPlayer"
    first = measure(client, doc, initialLife=400, rotationSeconds=1, enemyArmour=0)
    expect(first, BloodNovaLifeConsumed=100, BloodNovaTriggers=1,
           Group1TriggeredBloodNovaPlayerAverage=100 * 1.83 * 1.08)
    full = measure(client, doc, rotationSeconds=10)
    ground = 8 + 10 - full[prefix + "LastHitSeconds"]
    expect(full, BloodNovaLifeConsumed=100 + 75 + 56.25, BloodNovaTriggers=3,
           RotationLifeRemaining=168.75, Group1TriggeredBloodNovaPlayerGroundSeconds=ground,
           Group1TriggeredBloodNovaPlayerGroundDamage=ground * 605 / 60)


def verisium(client, path):
    limited = measure(client, with_ward(path, 200))
    expect(limited, VerisiumGenerated=3, VerisiumOverflow=1, SkillWardSpent=136)
    for ward, casts in ((67, 0), (68, 1), (200, 2)):
        doc = with_ward(path, ward)
        extra_skill(doc, "Metadata/Items/Gem/SkillGemFireball")
        with_conditions(doc, {"fireboltHits": 1})
        stats, issues = report(client, doc)
        if issues != (["missing"] if not casts else []):
            raise ValueError((ward, issues))
        expect(stats, Group1Uses=casts, VerisiumGenerated=2 * casts,
               VerisiumConsumed=2 * casts, FireboltHits=2 * casts, SkillWardSpent=68 * casts)
        if not casts:
            expect(stats, Group2Uses=8)


def slam(client, path):
    base = measure(client, with_ward(path, 51), enemyArmour=0)
    expect(base, RunicSlamsBoosted=0, SkillWardSpent=0)
    near = measure(client, with_ward(path, 52), enemyArmour=0)
    expect(near, RunicSlamsBoosted=1, SkillWardSpent=52,
           Group1TriggeredFistOfKalguurPlayerFirstHitSeconds=4 + near["Group1FirstHitSeconds"])
    short = measure(client, with_ward(path, 52), enemyArmour=0, rotationSeconds=5)
    expect(short, Group1TriggeredFistOfKalguurPlayerTriggers=1,
           Group1TriggeredFistOfKalguurPlayerStrikes=0)
    if near["FullDPS"] <= base["FullDPS"]:
        raise ValueError("Усиление руной не увеличило урон")


def spears(client, doc, count):
    for before, hits in ((0, 0), (2, 1)):
        stats = measure(client, doc, rotationSeconds=2.4, hazardDelay=1.2,
                        hazardsCrossed=1, fieldSpearsPlaced=count, fieldSpearsBeforePath=before)
        expect(stats, FieldSpearsPlaced=2 * count, FieldSpearsReplaced=2, Group1Strikes=hits)


def level_checks(client, files):
    path = Path(__file__).resolve().parents[2] / "testdata/native/triggered-supports.json"
    cases = json.loads(path.read_text(encoding="utf-8"))
    for row in cases["levels"]:
        for gem, metric in (("ConcussiveRunes", "Group1ConcussiveRunesPlayerWardCost"),
                            ("RuneforgedBlades", "Group1TriggeredRuneforgedBladesPlayerWardCost"),
                            ("SevirasDevotion", "Group1TriggeredBloodNovaPlayerAverage")):
            doc = with_ward(files["SupportGem" + gem], cases["ward"])
            doc.find(".//Gem").set("level", str(row["level"]))
            stats = measure(client, doc, **cases["conditions"])
            expected = row["bloodNovaAverage"] if gem == "SevirasDevotion" else row["cost"]
            expect(stats, **{metric: expected})
    doc = with_ward(files["SkillGemPoweredByVerisium"], cases["ward"])
    doc.find(".//Gem").set("quality", "20")
    expect(measure(client, doc), VerisiumDuration=30, VerisiumGenerated=3, VerisiumOverflow=1)


def verify_conditional(client, files):
    def example(name):
        return ET.parse(files[name]).getroot()

    level_checks(client, files)
    frozen(client, example("SupportGemFrozenVortex"))
    plague(client, example("SkillGemPoisonBurstArrow"),
           example("SupportGemBurstingPlague").findall(".//Gem")[1])
    wave(client, example("SupportGemWindWave"))
    runes(client, files["SupportGemConcussiveRunes"], False)
    runes(client, files["SupportGemRuneforgedBlades"], True)

    nova(client, example("SupportGemSevirasDevotion"))
    verisium(client, files["SkillGemPoweredByVerisium"])
    slam(client, files["SupportGemFistOfKalguur"])
    spears(client, example("SkillGemSpearfield"), 36)
    spears(client, example("SkillGemBonespearField"), 31)
