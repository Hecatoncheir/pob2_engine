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
    slot = doc.find(".//Slot[@name='Boots']")
    if slot is None:
        slot = ET.SubElement(doc.find(".//ItemSet"), "Slot", name="Boots", itemId="9")
        ET.SubElement(doc.find("Items"), "Item", id="9")
    boots = doc.find("Items/Item[@id='%s']" % slot.get("itemId"))
    boots.text = f"Runemastered Studded Boots\nWard: {ward}"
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


def detonate(client, doc):
    direct = measure(client, doc, trapDetonate=False)
    expect(direct, DetonateUses=4, DetonatedTraps=4, Group1DPS=0, Group2DPS=direct["FullDPS"])
    external = measure(client, doc, trapDetonate=True)
    expect(external, DetonateUses=4, DetonatedTraps=4, FullDPS=direct["FullDPS"])
    doc.findall(".//Skill")[1].set("includeInFullDPS", "false")
    empty, codes = report(client, doc)
    if codes != ["missing"]:
        raise ValueError(("Детонация без ловушек", codes))
    expect(empty, DetonateUses=0, FullDPS=0)


def dash(client, doc, ratio):
    before = measure(client, doc, hitChance=100, enemyMaxLife=1000, rotationSeconds=2)
    after = measure(client, doc, initialBloodLoss=400)
    # Потеря здоровья ограничена десятью процентами в секунду после попадания.
    lost = 100 * (2 - 0.8 / 0.9)
    expect(after, BloodLossConsumed=400, RendingDashLifeLoss=lost,
           RendingDashLifeLossPending=400 * ratio - lost, FullDPS=before["FullDPS"])


def worldcutter(client, doc):
    blood = measure(client, doc, onBloodStance=True, worldcutterStages=3)
    expect(blood, Group1Uses=3, WorldcutterBloodSeconds=10 - 2.666)
    sand = measure(client, doc, onBloodStance=False, onSandStance=True)
    expect(sand, WorldcutterBloodSeconds=0, Group1WorldcutterSandPlayerStrikes=24,
           Group1WorldcutterSandPlayerFirstHitSeconds=2.666 + 0.15)


def spell_levels(client, doc):
    item = doc.find("Items/Item")
    initial = item.text
    item.text += "\n+4 to Level of all Cold Spell Skills\n+3 к уровню всех чар"
    equipped = measure(client, doc)
    expect(equipped, SpellLevelBonus=7, EffectiveGemLevel=17)
    item.text = initial
    doc.find(".//Gem").set("level", "17")
    manual = measure(client, doc)
    expect(equipped, ManaCost=manual["ManaCost"], FullDPS=manual["FullDPS"])


def weapon_spell_levels(client, doc):
    items = doc.find("Items")
    active = items.find("ItemSet")
    for item_id, slot, bonus in (("2", "Weapon 1", 4), ("3", "Weapon 1 Swap", 1)):
        wand = ET.SubElement(items, "Item", id=item_id)
        wand.text = f"Rarity: RARE\nTest\nFrigid Wand\n--------\n+{bonus} to Level of all Cold Spell Skills"
        ET.SubElement(active, "Slot", name=slot, itemId=item_id)

    active.set("weaponSet", "1")
    expect(measure(client, doc), EffectiveGemLevel=14)
    active.set("useSecondWeaponSet", "true")
    expect(measure(client, doc), EffectiveGemLevel=11)


def triggered_spell_levels(client, doc):
    item = doc.find("Items/Item")
    initial = item.text
    item.text += "\n+3 to Level of all Spell Skills"
    equipped = measure(client, doc)
    item.text = initial
    curse = doc.findall(".//Skill")[0].findall("Gem")[1]
    fireball = doc.findall(".//Skill")[1].find("Gem")
    fireball.set("level", "13")
    only_hit = measure(client, doc)
    curse.set("level", "13")
    manual = measure(client, doc)
    if manual["FullDPS"] <= only_hit["FullDPS"]:
        raise ValueError("Повышение уровня проклятия при блоке не изменило урон следующих попаданий")
    expect(equipped, FullDPS=manual["FullDPS"], RotationManaSpent=manual["RotationManaSpent"])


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

    detonate(client, example("SkillGemDetonate"))
    dash(client, example("SkillGemRendingDash"), 0.4)
    dash(client, example("UniqueSkillGemRendingDash"), 0.5)
    worldcutter(client, example("SkillGemWorldcutter"))
    spell_levels(client, example("SkillGemComet"))
    weapon_spell_levels(client, example("SkillGemComet"))
    triggered_spell_levels(client, example("SkillGemCastCurseOnBlock"))
