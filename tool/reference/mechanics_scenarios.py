"""Контрольные сценарии механик через MCP, снимок GGG 27491293."""

import argparse
import json
import xml.etree.ElementTree as ET
from pathlib import Path

from gems import Client, ROOT, equip
from persistent_scenarios import Checks, expect, increases
from support_scenarios import report, with_conditions


def audit(cases, doc, inputs, issues):
    with_conditions(doc, inputs)
    stats, got = report(cases.client, doc)
    if got != issues:
        raise ValueError((doc.find(".//Gem").get("gemId"), inputs, issues, got))
    return stats


def runes(cases, prefix, cost):
    gem = prefix + "ConductiveRunes"
    hit = "Group1" + prefix.removeprefix("SkillGem") + "ConductiveRunesExplosionPlayer"
    conditions = {"rotationSeconds": 3, "hitChance": 100, "critChance": 0}
    without_armour = cases.build(gem)
    slots = without_armour.find("Items/ItemSet")
    slots.remove(slots.find("Slot[@name='Body Armour']"))
    empty = audit(cases, without_armour, conditions, ["missing"])
    expect(gem + " без защиты", empty, FullDPS=0, SkillWardSpent=0)

    def run(quality=0, **extra):
        doc = cases.build(gem)
        doc.find(".//Gem").set("quality", str(quality))
        return cases.evaluate(doc, **(conditions | extra))

    live = run()
    expect(gem, live, WardCost=cost, SkillWardSpent=3*cost,
           ConductiveRunesPlaced=30, ConductiveRunesReplaced=8,
           **{hit+"Strikes": 2, hit+"FirstHitSeconds": 1.7, hit+"Average": (6+118)/2*1.03})
    for label, inputs in [
        ("нет контакта", {"conductiveRuneContacts": 0}),
        ("контакт после исчезновения", {"conductiveRuneContactSeconds": 20}),
        ("ещё не взорвалась", {"rotationSeconds": 1.69}),
        ("промах", {"hitChance": 0}),
    ]:
        expect(gem + " " + label, run(**inputs), FullDPS=0)
    expect(gem + " три контакта", run(conductiveRuneContacts=3), **{hit+"Strikes": 6})
    expect(gem + " качество 20", run(quality=20), ConductiveRuneArmingSeconds=.3,
           ConductiveRuneDetonationSeconds=.2, **{hit+"FirstHitSeconds": 1.5})


def grounding_rod(cases):
    label = "Group1TriggeredLightningBurstPlayer"

    def run(beam="Arc", enabled=True, **inputs):
        doc = cases.build("SupportGemGroundingRod", beam)
        skill = doc.find(".//Skill")
        if not enabled:
            skill.remove(skill[-1])
        skill.append(cases.build("SupportGemElectrocute").find(".//Skill")[-1])
        doc.find(".//Item[@id='1']").text += "\nAdds 11 to 22 Lightning Damage to Attacks"
        cfg = dict(electrocutionThreshold=1, hitChance=100, critChance=0, enemyArmour=0)
        return cases.evaluate(doc, **(cfg | inputs))

    burst = run()
    expect("Разряд в стержень", burst, GroundingRodsApplied=2,
           **{label+"Triggers": 5, label+"Cooldown": .3, label+"Average": 18.615})
    without = run(enabled=False)
    expect("Урон вспышек", burst, FullDPS=without["FullDPS"] + burst[label+"DPS"])
    expect("Без разряда", run(None), **{label+"Triggers": 0})
    expect("Нет электризации", run(electrocutionThreshold=100000), **{label+"Triggers": 0})
    expect("Электризация израсходована", run(electrocuteConsumeRate=10), **{label+"Triggers": 0})


def deadly_resolve(cases):
    label = "Group1TriggeredDeadlyResolvePlayer"

    def run(armour=0, **inputs):
        doc = cases.build("SupportGemDeadlyResolve")
        if armour:
            doc.find(".//Item[@id='1']").text += f"\n+{armour} to Armour"
        cfg = dict(physicalHit=10, incomingInterval=.5, hitChance=100, critChance=0, enemyArmour=0)
        return cases.evaluate(doc, **(cfg | inputs))

    expect("Без входящих ударов", cases.evaluate(cases.build("SupportGemDeadlyResolve")),
           DeadlyResolvePeakStages=3, **{label+"Triggers": 0})
    expect("Без брони", run(), DeadlyResolveStagesGained=10, DeadlyResolveStagesSpent=10,
           **{label+"Average": 179.55, label+"FirstHitSeconds": 1, label+"Cooldown": .3})
    expect("Броня", run(1100), DeadlyResolveArmourMorePct=100, **{label+"Average": 359.1})
    expect("Предел", run(5000), DeadlyResolveArmourMorePct=200, **{label+"Average": 538.65})
    expect("Дальность", run(enemyDistance=3.1), **{label+"Triggers": 10, label+"Strikes": 0})
    expect("Промах", run(hitChance=0), **{label+"DPS": 0})
    expect("Редкие удары", run(incomingInterval=5), DeadlyResolvePeakStages=3, **{label+"Triggers": 2})


def stolen_modifiers(cases):
    def run(name, **kwargs):
        doc = cases.build("SupportGem" + name)
        cfg = dict(hitChance=100, critChance=0, enemyMaxLife=1000, enemyCurrentLife=350)
        return cases.evaluate(doc, **(cfg | kwargs))

    for name, duration, count in [("Behead", 30, 1), ("BeheadTwo", 20, 2), ("EinharsBeastrite", 300, 2)]:
        base = run(name)
        expect(name, base, BeheadActiveModifiers=0, BeheadDurationSeconds=duration, BeheadModifiersPerKill=count)
        choice = dict(stolenFire=True, stolenChaos=count == 2)
        active = run(name, rareKillsPerSecond=1, **choice)
        increases(name, "FullDPS", base, active)
        expect("Без повторного сложения", active, BeheadActiveModifiers=count)
        expect("До убийства", run(name, rareKillsPerSecond=.01, **choice), FullDPS=base["FullDPS"])
    expect("Цель выше порога", run("EinharsBeastrite", enemyCurrentLife=351), FullDPS=0, EinharDamageBlocked=1)


def combat_supports(cases):
    for name, count, duration in [("Behead", 1, 30), ("BeheadTwo", 2, 20)]:
        for seconds, chance, expected in [(10, 0, 0), (10, 100, 9*count), (40, 100, duration*count)]:
            doc = cases.build("SupportGem" + name)
            stats = audit(cases, doc, dict(rotationSeconds=seconds, hitChance=chance, rareKillsPerSecond=1), ["unsupported"])
            expect(f"{name} {seconds} с, {chance}%", stats, BeheadActiveModifiers=expected)
    for suffix in ("BreakEndurance", "Splinter", "SplinterTwo", "SplinterThree"):
        doc = cases.build("SkillGemArmourBreaker")
        support = cases.build("SupportGem" + suffix).find(".//Skill")[-1]
        doc.find(".//Skill").append(support)
        issues = [] if suffix == "BreakEndurance" else ["unavailable"]
        inputs = dict(enemyPower=10, enemyArmour=1, hitChance=100)
        expect("Заряд " + suffix, audit(cases, doc, inputs, issues), EnduranceChargesGained=int(not issues))
        inputs["enemyArmour"] = 100000
        expect("Броня цела " + suffix, audit(cases, doc, inputs, issues), EnduranceChargesGained=0)


def summoned_creatures(cases):
    data = json.loads((ROOT / "testdata/native/undead.json").read_text())
    for test in data["cases"]:
        key = test["gem"]
        doc = cases.build("SkillGem"+key, test.get("extra"))
        doc.find(".//Gem").set("quality", str(test.get("quality", 0)))
        result = audit(cases, doc, test.get("inputs", {}), test.get("issues", []))
        expect(key, result, **test["expected"])
    doc = cases.build("SkillGemSkeletalBrute")
    normal = cases.evaluate(doc, minionSpecial=True, campaignSpirit=108)
    doc.find(".//Gem").set("quality", "20")
    quality = cases.evaluate(doc, minionSpecial=True, campaignSpirit=108)
    expect("Качество громилы", quality, FullDPS=normal["FullDPS"],
           RotationHeavyStunPerSecond=1.4*normal["RotationHeavyStunPerSecond"])
    doc = cases.build("SkillGemBoneOffering")
    hit = dict(offeringMinionLife=1000, offeringHitDamage=60, offeringHitInterval=1)
    early = cases.evaluate(doc, **hit, offeringSpikeLifetime=0.5)
    normal = cases.evaluate(doc, **hit, offeringSpikeLifetime=8)
    increases("Гибель шипа до удара", "FullDPS", early, normal)
    doc = cases.build("SkillGemAscendancySummonInfernalHound")
    far = cases.evaluate(doc, enemyDistance=3)
    near = cases.evaluate(doc, enemyDistance=2)
    increases("Поджог от присутствия", "FullAilmentDPS", far, near)


def persistent_buffs(cases):
    doc = cases.build("SkillGemIceNova", "OakswornFlame")
    doc.findall(".//Gem")[1].set("quality", "20")
    off = cases.evaluate(doc, onOakswornRoots=False)
    on = cases.evaluate(doc, onOakswornRoots=True)
    expect("Пламя Старого дуба", on, OakswornGainFirePct=50, OakswornPathSeconds=4, OakswornRespawnSeconds=8)
    increases("Попадание над корнями", "FullDPS", off, on)
    herald = cases.evaluate(cases.build("UniqueSkillGemHeraldOfAsh"))
    expect("Вестник пепла с предмета", herald, HeraldOverkillThresholdPct=20, HeraldOverkillAsFirePct=39)
    doc = cases.build("SkillGemSkeletalCleric")
    doc.find(".//Skill").set("minionCount", "3")
    expect("Три скелета-священника", cases.evaluate(doc), SpiritReserved=66)


def siphon(cases):
    doc = cases.build("SkillGemIceNova", "SiphonElements")
    doc.findall(".//Gem")[1].set("quality", "20")
    config = doc.find(".//ConfigSet")
    ET.SubElement(config, "Input", name="thresholdMode", string="manual")
    cold = audit(cases, doc, {"freezeThreshold": 1}, ["unsupported"])
    expect("Вытягивание стихий, холод", cold, FreezeCount=3, SiphonColdChancePct=7,
           SiphonColdExpectedRemnants=3*.07)
    for skill, value, chance in [("Fireball", "Fire", "igniteChance"), ("Arc", "Lightning", "shockChance")]:
        doc = cases.build("SkillGem"+skill, "SiphonElements")
        stats = audit(cases, doc, {chance: 100, "rotationSeconds": 4}, ["unsupported"])
        expect(skill, stats, **{"Siphon"+value+"ExpectedRemnants": 3*.05})
    doc = cases.build("SkillGemOrbOfStorms", "Arc")
    doc.find(".//SkillSet").append(cases.build("SkillGemSiphonElements").find(".//Skill"))
    stats = audit(cases, doc, {"shockChance": 100, "rotationSeconds": 8}, ["unsupported"])
    expect("Сферы с шоком", stats, ShocksApplied=11, SiphonLightningExpectedRemnants=11*.05)


def bastion(cases):
    def run(elapsed, quality=0):
        doc = cases.build("SkillGemBastionOfLight")
        doc.find(".//Gem").set("quality", str(quality))
        return cases.evaluate(doc, bastionSecondsSinceStopped=elapsed, incomingDuration=4,
                              incomingHits=5, physicalHit=50)

    waiting = run(1.99)
    active = run(2)
    expect("Бастион заряжается", waiting, BastionChargeSeconds=2, IncomingIgniteDuration=4, ExpectedLightStuns=5)
    expect("Бастион действует", active, BastionActive=1, BastionDuration=8,
           LifeRegenPerSecond=waiting["LifeRegenPerSecond"]+738/60,
           MovementSpeedPct=waiting["MovementSpeedPct"]+20,
           IncomingIgniteDuration=0, IncomingElectrocuteDuration=0, ExpectedLightStuns=0)
    expect("Бастион истёк", run(10), IncomingIgniteDuration=4)
    expect("Качество продлевает Бастион", run(10, quality=20), BastionActive=1, BastionDuration=10)
    expect("Бастион истёк с качеством", run(12, quality=20), IncomingIgniteDuration=4)


def orb(cases):
    support = cases.build("SupportGemOverabundanceThree").find(".//Skill")[-1]
    doc = cases.build("SkillGemOrbOfStorms", "Arc")
    doc.find(".//Skill").append(support)
    stats = audit(cases, doc, {}, ["unsupported"])
    expect("Переизбыток III", stats, OrbLimit=2)
    support.set("enabled", "false")
    expect("Переизбыток III отключён", cases.evaluate(doc), OrbLimit=1)


def equipped_buff(cases, name, quality):
    doc = cases.build("SkillGemIceNova", name)
    doc.findall(".//Gem")[1].set("quality", str(quality))
    doc.find("Items/Item").text += "\n+500 to maximum Energy Shield\n+400 to Armour\n+100 to Evasion Rating"
    return doc


def regulation_damage(cases):
    def run(**inputs):
        return cases.evaluate(equipped_buff(cases, "ChargeInfusion", 0), **inputs)

    plain = run(rotationSeconds=9)
    frenzy = run(rotationSeconds=9, frenzyCharges=1)
    expect("Скорость без заряда", plain, Group1FirstHitSeconds=1, Group1Uses=9)
    expect("Скорость с зарядом ярости", frenzy, Group1FirstHitSeconds=1/1.17, Group1Uses=10)
    critical = run(rotationSeconds=4, powerCharges=1)
    expect("Критический удар с зарядом энергии", critical, FullDPS=42.5*1.15)
    fixed = run(rotationSeconds=4, powerCharges=1, critChance=50)
    expect("Явный итоговый шанс критического удара", fixed, FullDPS=42.5*1.50)

    incoming = dict(rotationSeconds=12, physicalHit=70, incomingInterval=1)
    defence = run(**incoming, enduranceCharges=1)
    expect("Заряд выносливости", defence, DefenceHits=12, PeakTemporaryArmour=468,
           PeakTemporaryEvasion=147, ChargeRegulationShieldWithEndurance=585,
           ChargeRegulationEnduranceSpent=1)
    increases("Предотвращённый урон", "IncomingLifeLost", defence, run(**incoming))


def regulation_timing(cases):
    def run(seconds, quality=0, **inputs):
        return cases.evaluate(equipped_buff(cases, "ChargeInfusion", quality),
                              rotationSeconds=seconds, **inputs)

    held = dict(powerCharges=1, frenzyCharges=1, enduranceCharges=2)
    expect("До списания", run(9.99, **held), SpiritReserved=30, ChargeRegulationTicks=0)
    expect("Все типы в момент списания", run(10, **held), ChargeRegulationTicks=1,
           ChargeRegulationPowerSpent=1, ChargeRegulationFrenzySpent=1,
           ChargeRegulationEnduranceSpent=1, EnduranceChargesRemaining=1)
    expect("До списания с качеством", run(12.39, 20, **held), ChargeRegulationInterval=12.4, ChargeRegulationTicks=0)
    expect("Списание с качеством", run(12.4, 20, **held), ChargeRegulationTicks=1, EnduranceChargesLastSpent=12.4)
    expect("Естественное истечение", run(21, **held), ChargeRegulationTicks=2,
           ChargeRegulationEnduranceSpent=1, EnduranceChargesExpired=1, EnduranceChargesRemaining=0)
    expect("Получение заряда одновременно с импульсом", run(10, powerChargeRate=.1),
           PowerChargesGained=1, ChargeRegulationPowerSpent=1, PowerChargesRemaining=0)
    alone = cases.evaluate(cases.build("SkillGemChargeInfusion"), rotationSeconds=10, powerCharges=1)
    expect("Только постоянное умение", alone, ChargeRegulationPowerSpent=1, ChargeRegulationFrenzySpent=0)

    inactive = equipped_buff(cases, "ChargeInfusion", 0)
    stats = audit(cases, inactive, dict(campaignSpirit=0, rotationSeconds=11, powerCharges=1), ["unsupported"])
    expect("Дефицит духа", stats, PowerChargesSpent=0, FullDPS=47.6, SpiritReservationDeficit=30)
    inactive.findall(".//Skill")[1].set("enabled", "false")
    expect("Умение выключено", cases.evaluate(inactive), SpiritReserved=0, FullDPS=47.6)


def regulation_storm(cases):
    doc = cases.build("SkillGemOrbOfStorms", "Arc")
    doc.find(".//SkillSet").append(cases.build("SkillGemChargeInfusion").find(".//Skill"))
    base = cases.evaluate(doc, rotationSeconds=11)
    power = cases.evaluate(doc, powerCharges=1)
    frenzy = cases.evaluate(doc, powerCharges=0, frenzyCharges=1)
    expect("Списание в расчёте грозы", power, StormTrials=128, ChargeRegulationPowerSpent=1)
    increases("Критический удар грозы", "FullDPS", base, power)
    increases("Скорость чар в расчёте грозы", "Group2Uses", base, frenzy)


def barrier(cases):
    motes = dict(strengthMotes=2, dexterityMotes=1, intelligenceMotes=2)
    doc = equipped_buff(cases, "AscendancyVirtuousBarrier", 0)
    active = cases.evaluate(doc, **motes)
    expect("Барьер с заданными частицами", active, MoteGainInterval=1.775, Life=1466, Armour=420,
           Evasion=132, EnergyShield=525, ManaRegenPerSecond=34.8*1.10,
           StrengthMotesMax=3, DexterityMotesMax=3, IntelligenceMotesMax=5)

    quality = equipped_buff(cases, "AscendancyVirtuousBarrier", 20)
    expect("Качество Барьера", cases.evaluate(quality, **motes), ManaRegenPerSecond=34.8*1.15)
    quality.find(".//SkillSet").append(cases.build("SkillGemAscendancyVirtuousBarrier").find(".//Skill"))
    expect("Дубликат Барьера", audit(cases, quality, motes, ["unsupported"]),
           ManaRegenPerSecond=34.8*1.15, Armour=420)

    empty = cases.evaluate(doc, strengthMotes=0, dexterityMotes=0, intelligenceMotes=0)
    expect("Барьер без частиц", empty, Life=1410, Armour=400, Evasion=126, EnergyShield=500, ManaRegenPerSecond=34.8)
    doc.findall(".//Skill")[1].set("enabled", "false")
    expect("Барьер выключен", cases.evaluate(doc, **motes), Life=1410, EnergyShield=500)


def cyclone(cases, fixture):
    suite = json.loads((ROOT / "testdata/native" / fixture).read_bytes())
    defaults = dict(hitChance=100, critChance=0, enemyArmour=0) | suite.get("inputs", {})
    for row in suite["cases"]:
        doc = cases.build(suite["gem"])
        items = doc.find("Items")
        for node in list(items):
            items.remove(node)
        ET.SubElement(items, "ItemSet", id="1")
        equip(doc, row.get("weapon", "two_hand_sword"))
        if cold := row.get("localCold"):
            items.find("Item[@id='2']").text += f"\nAdds {cold[0]} to {cold[1]} Cold Damage"
        gem = doc.find(".//Gem")
        gem.set("level", str(row.get("level", suite["level"])))
        gem.set("quality", str(row.get("quality", 0)))
        inputs = defaults | row.get("inputs", {})
        stats = audit(cases, doc, inputs, row.get("issues", []))
        expect(row["name"], stats, **row.get("expected", {}))
        if row.get("issues") and stats.get("FullDPS", 0):
            raise ValueError((row["name"], stats["FullDPS"]))


def bloodstone(cases):
    suite = json.loads((ROOT / "testdata/native/bloodstone-lances.json").read_bytes())
    spite = "SkillGemShatteringSpite"
    for row in suite["cases"]:
        doc = cases.build(row.get("main", spite))
        items = doc.find("Items")
        for node in list(items):
            items.remove(node)
        ET.SubElement(items, "ItemSet", id="1")
        equip(doc, "spear", "ShatteringSpite" if row.get("weapon", True) else "")
        if row.get("presence"):
            items.find("Item[@id='2']").text += f"\n{row['presence']}% increased Presence Area of Effect"
        doc.find(".//Gem").set("quality", str(row.get("quality", 0)))
        if row.get("appendSpite"):
            doc.find(".//SkillSet").append(cases.build(spite).find(".//Skill"))
        inputs = dict(hitChance=100, critChance=0, enemyArmour=0, enemyLeechResistance=0,
                      initialLife=1, igniteChance=0, shockChance=0, initialBloodstoneLances=0)
        stats = audit(cases, doc, inputs | row.get("inputs", {}), row.get("issues", []))
        expect(row["name"], stats, **row["expected"])


def hollow_case(cases, row):
    bell = "SkillGemAscendancyHollowResonance"
    doc = cases.build(bell)
    group_set = doc.find(".//SkillSet")
    for paired in group_set.findall("Skill")[1:]:
        group_set.remove(paired)
    if source := row.get("source", "IceNova"):
        group_set.append(cases.build("SkillGem" + source).find(".//Skill"))
    items = doc.find("Items")
    items.clear()
    items.set("activeItemSet", "1")
    ET.SubElement(items, "ItemSet", id="1")
    equip(doc, row.get("weapon", "staff"))
    doc.find(".//Gem").set("quality", str(row.get("quality", 0)))
    if extra := row.get("extraSkill"):
        group_set.append(cases.build("SkillGem" + extra).find(".//Skill"))
    if support := row.get("support"):
        doc.find(".//Skill").append(cases.build("SupportGem" + support).find(".//Skill")[-1])
    return doc


def hollow(cases):
    fixture = ROOT / "testdata/native/hollow-resonance.json"
    suite = json.loads(fixture.read_text(encoding="utf-8"))
    inputs = dict(rotationSeconds=10, critChance=100, hitChance=100, enemyArmour=0, enemyDistance=2)
    for row in suite["cases"]:
        doc = hollow_case(cases, row)
        stats = audit(cases, doc, inputs | row.get("inputs", {}), row.get("issues", []))
        expect(row["name"], stats, **row["expected"])


def hand_contacts(cases):
    doc = cases.build("SkillGemHandOfChayula")
    with_conditions(doc, {"critChance": 100})
    mark, curse = doc.findall(".//Gem")[1:]
    both = cases.evaluate(doc)
    for nested in (mark, curse):
        nested.set("enabled", "false")
        increases("Длань", "FullDPS", cases.evaluate(doc), both)
        first = cases.evaluate(doc, rotationSeconds=2)
        expect("Первый удар", first, FullDPS=9.75)
        nested.set("enabled", "true")
    mark.set("enabled", "false")
    curse.set("enabled", "false")
    solo = audit(cases, doc, {"rotationSeconds": 10}, ["missing"])
    expect("Без вложений", solo, FullDPS=15.6)


def mortar_damage(cases):
    # Арбалет 6–11, 80% урона обращено в огонь. На 10-м уровне
    # с баллистой остаётся 3–5 физического урона и 11–19 огнём.
    for level, damage in ((1, 4.64625), (5, 7.00875), (9, 9.37125), (10, 10.08),
                          (11, 10.71), (15, 14.09625), (20, 20.08125)):
        doc = cases.build("SkillGemMortarCannon")
        doc.find(".//Skill").findall("Gem")[1].set("level", str(level))
        expect(f"Граната {level}", cases.evaluate(doc), Group1Mortar1SteadyHitDPS=damage,
               Group1Mortar1Explosions=3, FullHitDPS=damage / 2)


def socketed_attacks(cases):
    mortar_damage(cases)
    doc = cases.build("SkillGemMortarCannon")
    flash = cases.build("SkillGemFlashGrenade").find(".//Gem")
    doc.find(".//Skill").append(flash)
    expect("Две гранаты", cases.evaluate(doc), Group1Mortar1Shots=3,
           Group1Mortar2Shots=2, Group1Mortar2Explosions=2, RotationManaSpent=25)
    for gem in doc.findall(".//Gem")[1:]:
        gem.set("enabled", "false")
    empty = audit(cases, doc, {}, ["missing"])
    if empty.get("FullDPS"):
        raise ValueError("Урон мортиры без гранат")
    doc = cases.build("SkillGemSummonMercenaryCompanion")
    doc.findall(".//Gem")[1].set("enabled", "false")
    expect("Без атаки", audit(cases, doc, {}, ["missing"]), FullDPS=0)
    attack = cases.build("SkillGemArmourBreaker").find(".//Gem")
    doc.find(".//Skill").append(attack)
    partial = audit(cases, doc, {"companionMana": 10}, ["unsupported"])
    expect("Мана спутника", partial, Group1CompanionStrikes=2,
           Group1CompanionManaSpent=8, RotationManaSpent=0)


def mortar_supports(cases):
    # Поддержка баллисты может быть неприменима к самой гранате.
    def run(name, **inputs):
        doc = cases.build("SkillGemMortarCannon")
        support = cases.build("SupportGem" + name).findall(".//Gem")[-1]
        doc.find(".//Skill").append(support)
        return cases.evaluate(doc, **inputs)

    expect("Спешные тотемы II", run("AncestralUrgencyTwo"),
           TotemPlacementSeconds=0.5, Group1Mortar1Interval=5/3,
           Group1Mortar1Shots=5, Group1Mortar1Explosions=3)
    expect("Рост скорости", run("EscalatingTotems"),
           Group1ChainDuration=15.6, Group1Mortar1Shots=6)
    expect("Разделение", run("SplinteringTotemTwo"),
           Group1Mortar1Shots=15, Group1Mortar1Explosions=7)
    expect("Область после разделения", run("SplinteringTotemTwo", chainImpactOffset=2.1),
           Group1Mortar1Shots=15, Group1Mortar1Explosions=1)
    expect("Прочность", run("HardyTotemsThree", baseTotemLife=1000),
           TotemMaximumLife=1250)
    alone = run("GreatwoodTwo", nearbyAlliedTotems=0, chainImpactOffset=2.3)
    nearby = run("GreatwoodTwo", nearbyAlliedTotems=2, chainImpactOffset=2.3)
    expect("Рядом с тотемами", nearby, TotemDamageMorePct=12, Group1Mortar1Explosions=3)
    increases("Соседние тотемы", "FullDPS", alone, nearby)


def azmeri_wolf(cases):
    doc = cases.build("SkillGemWolfLunarBlessing", "AzmerianWolf")
    plain = cases.evaluate(doc, wolfBasicOnly=True)
    active = cases.evaluate(doc, wolfBasicOnly=False)
    howl = cases.evaluate(doc, wolfHowlSeconds=5)
    expect("Вой", howl, AzmeriHowls=1, PrimalInspirationSeconds=5)
    increases("Воодушевление героя", "Group2DPS", active, howl)
    increases("Кровотечение", "FullAilmentDPS", plain, active)
    increases("Волк луны", "AzmeriLunarCold", {}, active)
    doc.find(".//Skill").set("enabled", "false")
    expect("Без благословения", cases.evaluate(doc), AzmeriLunarCold=0)


def wolf_attacks(cases):
    metric = "Group1WolfLunarBlessingBeamAttackPlayerStrikes"
    for gem in ("WolfShred", "WolfCrossSlash", "WolfPounce", "Fireball"):
        doc = cases.build("SkillGemWolfLunarBlessing")
        groups = doc.find(".//SkillSet")
        groups.remove(groups.findall("Skill")[1])
        groups.append(cases.build("SkillGem" + gem).find(".//Skill"))
        stats = cases.evaluate(doc)
        if (stats.get(metric, 0) > 0) != (gem != "Fireball"):
            raise ValueError(f"{gem} — неверное условие появления лунного луча")


def pack_blessing(cases):
    for gem in ("WolfPack", "WerewolfPack", "HyenaCackle"):
        doc = cases.build("SkillGemWolfLunarBlessing", gem)
        stats = cases.evaluate(doc, currentRage=10)
        value = stats["Group3LunarAttackColdDPS"]
        if (value > 0) != (gem != "HyenaCackle"):
            raise ValueError(f"{gem} — усиление не той стаи")
        doc.find(".//Skill").set("enabled", "false")
        without = cases.evaluate(doc)
        expect(gem, without, Group3LunarAttackColdDPS=0)
        if value > 0:
            increases(gem, "Group3DPS", without, stats)


def no_event(stats, *keys):
    for key in keys:
        if stats.get(key, 0) != 0:
            raise ValueError((key, stats[key]))


def conditional_attacks(cases):
    doc = cases.build("SkillGemWolfPounce")
    doc.find(".//Skill").append(cases.build("SkillGemSnipersMark").find(".//Gem"))
    mark = cases.evaluate(doc, markDeathSeconds=1)
    expect("Вложенная метка", mark, HandMarkTriggers=1, HandMarkManaSpent=42)
    no_event(mark, "PredatorMarks", "PredatorWolvesSummoned")
    doc = cases.build("SkillGemBladePlunge")
    short = cases.evaluate(doc, supportChannelSeconds=4, rotationSeconds=2)
    no_event(short, "PlungeBladesExploded", "Group1BladePlungeFinalExplosionPlayerStrikes")
    doc = cases.build("SkillGemCorpseCloud")
    no_event(cases.evaluate(doc, nearbyCorpses=0), "Group1GasClouds", "FullDPS")
    doc = cases.build("SkillGemCorpseCloud")
    early = cases.evaluate(doc, rotationSeconds=1, ignitedGround=True)
    no_event(early, "Group1GasExplosions", "FullDPS")


def flame_triggers(cases):
    for gem, effect in (("Frostflame", "Freeze"), ("Chargedflame", "Electrocute")):
        doc = cases.build("SkillGemBlueflameBracers" + gem)
        normal = cases.evaluate(doc)
        weaker = cases.evaluate(doc, enemyAilmentThreshold=200)
        increases(gem, "BlueFlame" + effect + "Multiplier", weaker, normal)
        no_event(cases.evaluate(doc, igniteChance=0), "Group1Strikes", "BlueFlameIgnites")
        doc.find(".//SkillSet").remove(doc.findall(".//Skill")[1])
        no_event(cases.evaluate(doc), "Group1Strikes", "FullDPS")


def supported_action(cases, active, support, **inputs):
    doc = cases.build("SkillGem" + active)
    doc.find(".//Skill").append(cases.build("SupportGem" + support).find(".//Skill")[-1])
    return cases.evaluate(doc, **inputs)


def lightning_variants(cases):
    def run(active, support, added):
        doc = cases.build("SkillGem" + active)
        doc.find(".//Skill").append(cases.build("SupportGem" + support).find(".//Skill")[-1])
        doc.find(".//Item[@id='1']").text += f"\nAdds {added} to {2 * added} Lightning Damage to Attacks"
        return cases.evaluate(doc, nearbyDrenchedEnemies=3, shockChance=100, shockedForRift=5, nearbyEnemies=2)

    for active, hits in (("WolfPounce", 6), ("BladePlunge", 54), ("BlueflameBracersChargedflame", 48)):
        for added in (10, 20):
            stats = run(active, "DeadlyCurrent", added)
            expect(active, stats, DeadlyCurrentNearbyHits=hits, DeadlyCurrentNearbyDamage=hits * .75 * 1.5 * added)
    rift = run("BlueflameBracersChargedflame", "ShockingRift", 10)
    expect("Разлом от атаки", rift, Group1TriggeredShockingRiftAttackPlayerAverage=7.98, RiftShocksConsumed=3)
    no_event(rift, "Group1TriggeredShockingRiftPlayerTriggers")
    shocks = run("WolfPounce", "StaticShocks", 10)
    expect("Собственный и добавленный урон", shocks, StaticShockNearbyDamage=791.34, StaticShockNearbyHits=22)


def sequence_hits(cases):
    cast = supported_action(cases, "WolfPounce", "StompingGround", travelFootsteps=3)
    expect("Шаги броска", cast, Group1Uses=2, Group1StompingGroundShockwavePlayerTriggers=2,
           Group1StompingGroundShockwavePlayerStrikes=6)
    crit = supported_action(cases, "BladePlunge", "ManaFlare", critChance=100)
    expect("Общая перезарядка", crit, Group1Uses=6, Group1Strikes=12,
           Group1TriggeredManaFlareAttackPlayerTriggers=6, RotationManaSpent=140)
    plain = supported_action(cases, "BladePlunge", "ManaFlare", critChance=0)
    no_event(plain, "Group1TriggeredManaFlareAttackPlayerTriggers")
    expect("Без критических ударов", plain, RotationManaSpent=crit["RotationManaSpent"])
    paid = supported_action(cases, "BladePlunge", "ManaFlareTwo")
    expect("При оплате с полной маной", paid, Group1TriggeredManaFlareTwoAttackPlayerTriggers=2,
           Group1TriggeredManaFlareTwoAttackPlayerManaConsumed=425)
    trap = supported_action(cases, "FreezingTrap", "DarktonguesReproach", enemyPinned=True)
    expect("Пригвождение до попадания", trap, Group1TriggeredBoneSpirePlayerTriggers=1)
    no_event(supported_action(cases, "FreezingTrap", "DarktonguesReproach"), "Group1TriggeredBoneSpirePlayerTriggers")
    frozen = supported_action(cases, "FireTrap", "Frostfire", enemyFrozen=True, igniteChance=100)
    expect("Поджог от ловушки", frozen, FrostfireConsumed=1)


def automatic_actions(cases):
    charge = "BlueflameBracersChargedflame"
    nova = supported_action(cases, charge, "SevirasDevotion")
    expect("Волна от разряда", nova, Group1Strikes=16, BloodNovaTriggers=3,
           Group1TriggeredBloodNovaPlayerStrikes=3, BloodNovaLifeConsumed=815.15625)
    no_event(supported_action(cases, charge, "SevirasDevotion", igniteChance=0),
             "BloodNovaTriggers", "BloodNovaLifeConsumed")
    cold = supported_action(cases, "BlueflameBracersFrostflame", "DarktonguesReproach", enemyPinned=True)
    expect("Один расход на два попадания", cold, Group1Strikes=2, Group1TriggeredBoneSpirePlayerTriggers=1)
    # Разряд поглощает поджог в момент его наложения. Огненная часть
    # разряда может наложить свой поджог, повторный запуск ограничен перезарядкой.
    nested = supported_action(cases, "BlueflameBracersFrostflame", "ElementalDischarge", rotationSeconds=2)
    expect("Вложенный разряд", nested, Group2Strikes=1, DischargedAilments=1,
           Group1TriggeredElementalDischargePlayerFireTriggers=1, Group1AppliedIgniteDPS=.6)
    no_event(nested, "Group2AppliedIgniteDPS")
    empty = supported_action(cases, "CorpseCloud", "ElementalDischarge", enemyShocked=True)
    no_event(empty, "ElementalDischarges", "DischargedAilments")
    burst = supported_action(cases, "CorpseCloud", "ElementalDischarge",
                             enemyShocked=True, enemyFrozen=True, ignitedGround=True)
    expect("Взрыв газа", burst, ElementalDischarges=1, DischargedAilments=2,
           Group1TriggeredElementalDischargePlayerColdTriggers=1, Group1TriggeredElementalDischargePlayerLightningTriggers=1)


def object_triggers(cases):
    cloud = cases.build("SupportGemCloudOfVipers")
    no_event(cases.evaluate(cloud, hitChance=0), "Group1CloudOfVipersAttackPlayerTriggers")
    spell = supported_action(cases, "CorpseCloud", "CloudOfVipers")
    expect("Облако от чар", spell, Group1CloudOfVipersSpellPlayerTriggers=6)
    burnt = supported_action(cases, "CorpseCloud", "CloudOfVipers", ignitedGround=True)
    no_event(burnt, "Group1CloudOfVipersSpellPlayerTriggers")
    shadows = cases.build("SupportGemVolatileShades")
    no_event(cases.evaluate(shadows, shadeLifetime=5), "Group1TriggeredVolatileShadesExplosionPlayerTriggers")
    sun = cases.build("SupportGemSoleraisSpite")
    no_event(cases.evaluate(sun, igniteChance=100), "SoleraiSuns", "IgniteDPS")
    for gem in ("GasArrow", "GasGrenade", "PoisonTrap"):
        expect(gem, supported_action(cases, gem, "CloudOfVipers"), ViperPeak=2)


def hireling_events(cases):
    suite = json.loads((ROOT / "testdata/native/hireling.json").read_bytes())

    def build(support, gem="SummonMercenaryCompanion"):
        doc = cases.build("SkillGem" + gem)
        key = "SupportGem" + support
        child = next(v for v in cases.build(key).iter("Gem") if v.get("gemId").endswith("/" + key))
        doc.find(".//Skill").append(child)
        return doc

    for row in suite["cases"]:
        key, inputs = row["support"], row["inputs"]
        before = cases.evaluate(cases.build("SkillGemSummonMercenaryCompanion"), **inputs)
        after = cases.evaluate(build(key), **inputs)
        expect(key, after, FullMinionDPS=after["FullDPS"], **row.get("expected", {}))
        no_event(after, "RotationManaSpent", "MorriganGuardGranted")
        for field in row.get("expected", {}):
            no_event(before, field)
        if "increases" in row:
            increases(key, row["increases"], before, after)
    for key in ["DeadlyCurrent", "ShockingRift"]:
        audit(cases, build(key), {}, ["missing"])
    for key in suite["forbidden"]:
        for gem in (["SummonMercenaryCompanion", "AzmerianWolf"] if key == "Soulbreaker" else ["SummonMercenaryCompanion"]):
            before = cases.evaluate(cases.build("SkillGem" + gem))
            after = audit(cases, build(key, gem), {}, ["unavailable"])
            expect(key, after, FullDPS=before["FullDPS"])
            no_event(after, "TriggeredDPS")


def impact_quality(cases):
    def run(gem, quality, extra=None, **inputs):
        doc = cases.build("SkillGem" + gem, extra)
        doc.find(".//Gem").set("quality", str(quality))
        return cases.evaluate(doc, **inputs)

    jump = run("MoltenCrash", 20, currentRage=30, moltenCrashDistance=3)
    expect("Прыжок", jump, Group1Uses=5, Group1Strikes=10, MoltenCrashTravelSeconds=.3,
           MoltenCrashFissureSeconds=10, MoltenCrashRageSpent=30,
           MoltenCrashExtraFissures=3, FissuresCreated=13, MoltenCrashPeakFissures=8)
    outside, inside = [run("MoltenCrash", 0, "FuriousSlam", currentRage=30, fissuresInRange=n) for n in (0, 1)]
    no_event(outside, "FissureAftershocks")
    expect("Повторные толчки", inside, FissureAftershocks=3, Group1Strikes=11)
    increases("Повторные толчки", "FullDPS", outside, inside)
    for gem, field in [("VolatileDead", "VolatileExplosions"), ("ProfaneRitual", "ProfaneRitualsCompleted")]:
        basic, better = [run(gem, q, nearbyCorpses=10, rotationSeconds=30) for q in (0, 20)]
        expect(gem, basic, **{field: 10})
        expect(gem, better, CorpsesPreserved=1, **{field: 11})
        increases(gem, "FullDPS", basic, better)
    early = run("VolatileDead", 0, rotationSeconds=2)
    expect("Поджог до взрыва", early, VolatileCoreIgnites=2, FullDPS=4.92)
    no_event(early, "VolatileExplosions", "Group1Strikes")
    late = run("VolatileDead", 0, coreApproachSeconds=5)
    no_event(late, "VolatileCoreIgnites")
    for gem, field, params in [
        ("ShieldCharge", "ShieldDistanceMorePct", {"shieldChargeDistancePct": 100}),
        ("LightningWarp", "ShockTakenPct", {"shockChance": 100}),
        ("ArcticArmour", "ArcticStages", {}),
        ("EnervatingNova", "ElectrocutionBuildupPct", {}),
        ("LeapSlam", "FullDPS", {"enemyArmour": 100, "enemyBrokenArmour": True, "hitChance": 100}),
    ]:
        basic, better = [run(gem, q, **params) for q in (0, 20)]
        increases(gem, field, basic, better)
    expect("Расход разрушения", better, ArmourBreakConsumed=1)
    intact = run("LeapSlam", 0)
    expect("Целая броня", run("LeapSlam", 20), FullDPS=intact["FullDPS"])


def event_quality(cases):
    lightning_variants(cases)
    sequence_hits(cases)
    automatic_actions(cases)
    object_triggers(cases)
    conditional_attacks(cases)
    flame_triggers(cases)
    wolf_attacks(cases)
    azmeri_wolf(cases)
    pack_blessing(cases)
    mortar_supports(cases)
    hand_contacts(cases)
    socketed_attacks(cases)
    hireling_events(cases)
    impact_quality(cases)
    suite = json.loads((ROOT / "testdata/native/event-quality.json").read_bytes())
    for row in suite["cases"]:
        doc = cases.build(row["gem"])
        doc.find(".//Gem").set("quality", str(row["quality"]))
        inputs = {"rotationSeconds": 10, **row.get("inputs", {})}
        stats = audit(cases, doc, inputs, row.get("issues", []))
        expect(row["gem"] + " " + str(row["quality"]), stats, **row["expected"])


def decay_herald(cases):
    name = "HeraldOfChayula"
    gem = "SkillGem" + name
    expect("Гнев Спящего", cases.evaluate(cases.build(gem)), LinkedActions=1,
           ChayulaDecayPerHit=29, ChayulaExplosionRadius=20, ChayulaIndicator=291,
           DreamersWrathSeconds=0.6, DreamersWrathUses=1, DecayConsumed=100,
           ChayulaDecayRemaining=0, NearbyChaosExplosionDamage=100, NearbyRawExplosionDPS=20)
    no_event(cases.evaluate(cases.build(gem), initialDecay=99), "ChayulaExplosions", "DecayConsumed")
    mace = "SkillGemPlayerDefault2HMace"
    base = cases.evaluate(cases.build(mace))
    normal = cases.evaluate(cases.build(mace, name))
    expect("Удары без поглощения", normal, ChayulaAttackHits=12, ChayulaDecayApplied=348,
           ChayulaDecayRemaining=348, FullDPS=base["FullDPS"])
    used = cases.evaluate(cases.build(mace, name), dreamersWrathAtDecay=50, nearbyEnemies=1)
    expect("Время Гнева в ротации", used, DreamersWrathUses=4, ChayulaAttackHits=9,
           ChayulaDecayConsumed=232, ChayulaDecayRemaining=29, FullDPS=5.90625)
    doc = cases.build(mace, name)
    group = doc.findall(".//Skill")[-1]
    group.find("Gem").set("quality", "20")
    for support in ("MagnifiedEffectTwo", "CloseCombatTwo", "ChaosInfusion"):
        group.append(cases.build("SupportGem" + support).find(".//Skill")[-1])
    killed = cases.evaluate(doc, chayulaKillingHit=2, nearbyEnemies=3, enemyDistance=2)
    expect("Смертельная атака с поддержками", killed, ChayulaKillingBlows=1,
           ChayulaExplosionRadius=24 * 1.45**0.5, ChayulaCloseCombatPct=18,
           NearbyChaosExplosionDamage=58 * 1.18 * 1.2, FullDPS=base["FullDPS"])
    group[-1].set("enabled", "false")
    expect("Отключено насыщение хаосом", cases.evaluate(doc), NearbyChaosExplosionDamage=58 * 1.18)
    no_event(cases.evaluate(cases.build("SkillGemIceNova", name)), "ChayulaAttackHits")
    shared = cases.evaluate(cases.build("SkillGemSoulExtraction", name),
                            initialDecay=500, dreamersWrathAtDecay=300)
    expect("Общий запас Разложения", shared, ChayulaDecayConsumed=500, DecayConsumed=500,
           ExtractionEmpoweredSeconds=0)


def plague_herald(cases):
    gem = "SkillGemHeraldOfPlague"
    doc = cases.build(gem)
    expect("Перенос яда", cases.evaluate(doc), SpiritReserved=30, PlagueSpreadRadius=16,
           PlagueTransfers=6, PlagueSpreadDamage=450, PlagueHinderChance=19, PlagueExpectedHinders=1.14)
    doc.find(".//Gem").set("quality", "20")
    expect("Качество Вестника чумы", cases.evaluate(doc), PlagueHinderChance=39, PlagueExpectedHinders=2.34)
    for condition in ({"plaguePoisonedKills": 0}, {"nearbyEnemies": 0}, {"baseKills": 0}):
        no_event(cases.evaluate(cases.build(gem), **condition), "PlagueTransfers", "PlagueSpreadDamage")
    doc = cases.build("SkillGemPlayerDefault2HMace", "HeraldOfPlague")
    group = doc.findall(".//Skill")[-1]
    group.append(cases.build("SupportGemClarity").find(".//Skill")[-1])
    active = cases.evaluate(doc, nearbyEnemies=3, plaguePoisonedKills=1, poisonChance=100)
    expect("Яд атаки и Ясность", active, SpiritReserved=40, PlagueSpreadPoisonDPS=5.25,
           PlagueSpreadSeconds=4, PlagueSpreadDamage=63)
    group[-1].set("enabled", "false")
    idle = cases.evaluate(doc)
    expect("Отключена Ясность", idle, SpiritReserved=30, FullDPS=active["FullDPS"])
    if idle["ManaRegenPerSecond"] >= active["ManaRegenPerSecond"]:
        raise ValueError("Ясность не увеличила восстановление маны")


def blood_herald(cases):
    doc = cases.build("SkillGemHeraldOfBlood")
    inputs = dict(enemyDistance=2, baseKills=2, nearbyEnemies=2, bloodLossOnKill=200)
    expect("Взрыв без кровавой земли", cases.evaluate(doc, **inputs), HeraldBloodBaseAverage=51.5,
           HeraldBloodLossDamage=30, HeraldBloodExplosionAverage=81.5, NearbyRawExplosionDPS=32.6)
    for name in ("CloseCombatTwo", "MagnifiedEffectTwo"):
        doc.find(".//Skill").append(cases.build("SupportGem" + name).find(".//Skill")[-1])
    expect("Бой вплотную и кровопотеря", cases.evaluate(doc), HeraldBloodBaseAverage=60.77,
           HeraldBloodLossDamage=30, HeraldBloodExplosionAverage=90.77,
           HeraldBloodExplosionRadius=15 * 1.45**0.5, NearbyRawExplosionDPS=36.308)
    no_event(cases.evaluate(doc, bloodLossOnKill=0, killBlood=True), "HeraldBloodExplosionAverage")
    no_event(cases.evaluate(doc, bloodLossOnKill=200, nearbyEnemies=0), "NearbyPhysicalExplosionDamage")


def queen_herald(cases):
    doc = cases.build("SkillGemUniqueAtziriHerald")
    active = audit(cases, doc, {"enemyRare": False}, [])
    expect("Глашатай царицы в перчатках", active, QueenHeraldExplosionPct=15,
           QueenHeraldExplosionAverage=30, QueenHeraldDestroyedCorpses=2, NearbyRawExplosionDPS=12)
    rare = audit(cases, doc, {"enemyRare": True}, [])
    expect("Взрыв редкого врага", rare, QueenHeraldRemainingCorpses=2)
    no_event(rare, "QueenHeraldDestroyedCorpses")
    items = doc.find(".//ItemSet")
    items.remove(items.find("Slot[@name='Gloves']"))
    raw = cases.client.check(ET.tostring(doc, encoding="unicode"), {})
    no_event(raw["stats"], "QueenHeraldExplosions", "NearbyPhysicalExplosionDamage")
    if not any("Проницательность Атзири" in i["message"] for i in raw["issues"]):
        raise ValueError("Пропущено требование уникальных перчаток")


def spell_casters(cases):
    magus = "SkillGemDemonMagus"
    copy = "SkillGemDeadRinger"
    single = cases.evaluate(cases.build(magus))
    expect("Демон с Кольцом льда", single, Group1MinionCount=1, Group1CasterSlot2Hits=10,
           RotationManaSpent=120, FullMinionDPS=54.88, FullDPS=54.88)
    slow = cases.evaluate(cases.build(copy))
    expect("Копия с Кольцом льда", slow, SpiritReserved=100, Group1CasterSlot2Hits=7,
           RotationManaSpent=84, FullDPS=33.712)
    for name in (magus, copy):
        doc = cases.build(name)
        doc.find(".//Gem").set("quality", "20")
        if name == magus:
            expect("Качество демона", cases.evaluate(doc), Group1CasterLifeMorePct=20, FullDPS=54.88)
        else:
            expect("Качество копии", cases.evaluate(doc), FullDPS=40.376)

    doc = cases.build(copy)
    doc.find(".//Item").text += "\n+3 to Level of all Minion Skills"
    expect("Уровень от предмета", cases.evaluate(doc, rotationSeconds=4), Group1MinionGemLevel=13, FullDPS=25.76)
    doc = cases.build(magus)
    doc.find(".//Item").text += "\n100% increased Spell Damage\nMinions deal 50% increased Damage"
    expect("Отдельный урон героя", cases.evaluate(doc), FullDPS=82.32)

    doc = cases.build(magus)
    group = doc.find(".//Skill")
    ball = cases.build("SkillGemFireball").find(".//Gem")
    group.append(ball)
    expect("Вторые чары начаты", cases.evaluate(doc, rotationSeconds=2),
           Group1CasterSlot2Hits=1, Group1CasterSlot3Starts=1, Group1CasterSlot3Hits=0, RotationManaSpent=29)
    group.remove(ball)
    group.insert(1, ball)
    expect("Обратный порядок", cases.evaluate(doc, rotationSeconds=2),
           Group1CasterSlot2ManaCost=17, Group1CasterSlot3ManaCost=12, Group1CasterSlot3Hits=0)
    ball.set("enabled", "false")
    expect("Выключенные чары", cases.evaluate(doc, rotationSeconds=10), Group1CasterSpells=1, Group1CasterSlot3Hits=10, FullDPS=54.88)
    group.findall("Gem")[-1].set("enabled", "false")
    missing = audit(cases, doc, {}, ["missing"])
    if missing.get("FullDPS", 0):
        raise ValueError("Без вложенных чар появился урон")

    for support, fields in [
        ("SpellEcho", dict(Group1CasterSlot2Hits=2, Group1CasterSlot2Uses=1, RotationManaSpent=36)),
        ("FeedingFrenzy", dict(FullDPS=71.12)),
        ("ArcaneTempoTwo", dict(Group1CasterSlot2CastSeconds=1 / 1.2)),
    ]:
        doc = cases.build(magus)
        doc.find(".//Skill").append(cases.build("SupportGem" + support).findall(".//Skill/Gem")[-1])
        expect(support, cases.evaluate(doc, rotationSeconds=4), **fields)

    wait = cases.evaluate(cases.build(magus), initialMana=0, rotationSeconds=2)
    expect("Восстановление маны", wait, Group1CasterSlot2Hits=1, Group1CasterSlot2ManaWaits=1, RotationManaSpent=24)
    together = cases.evaluate(cases.build(magus, "Fireball"), rotationSeconds=4)
    expect("Одновременные чары героя и демона", together, FullMinionDPS=54.88, Group2Uses=3, RotationManaSpent=188)
    duplicate = audit(cases, cases.build(copy, "DeadRinger"), {}, ["unsupported"])
    expect("Повторный призыв копии", duplicate, SpiritReserved=100, FullDPS=33.712)


def conditional_quality(cases):
    def run(name, quality, extra=None, **inputs):
        doc = cases.build("SkillGem" + name, extra)
        doc.find(".//Gem").set("quality", str(quality))
        return cases.evaluate(doc, **inputs)

    expect("Добивание", run("PowerSiphon", 20, enemyLifePct=5), Group1Culls=1, PowerChargesGained=1)
    expect("Дальность", run("ShadowExtraction", 20), ActionMeleeRangeBonus=.4)
    for pct, radius in [(49.99, 20), (50, 20*2**.5), (100, 20)]:
        expect("Время проклятия", run("Hexblast", 20, hexElapsedPct=pct), SkillRadius=radius)
    increases("Зрелое проклятие", "FullDPS", run("Hexblast", 0, hexElapsedPct=50), run("Hexblast", 20, hexElapsedPct=50))
    for name, total, repeats in [("Spearfield", 36, 12), ("BonespearField", 31, 10)]:
        inputs = dict(hazardDelay=1, hazardsCrossed=12, trapRearms=1, fieldSpearsPlaced=total, fieldSpearsBeforePath=8)
        no_event(run(name, 0, **inputs), "FieldRearms")
        expect(name, run(name, 20, **inputs), FieldRearms=repeats)
    for quality, stun in [(0, 2400), (20, 2800)]:
        loss = run("BloodhoundsMark", quality, markedPhysicalDot=100, markedMissingLife=200)
        expect("Кровопотеря", loss, MarkedBloodLoss=800, StunFromBloodLoss=stun)
    for name, condition in [("SkeletalReaver", "minionSpecial"), ("SolarOrb", "enemyIgnited")]:
        increases(name, "FullDPS", run(name, 0, **{condition: True}), run(name, 20, **{condition: True}))
        idle = run(name, 0, **{condition: False})
        expect(name + " без условия", run(name, 20, **{condition: False}), FullDPS=idle["FullDPS"])
    for culture in ("Maraketh", "Karui", "Vaal", "Kalguur"):
        name = "CulturalBanner" + culture
        inputs = {"runeContact" if culture == "Kalguur" else "bannerCrossed": True}
        increases(name, "FullDPS", run(name, 0, "IceNova", **inputs), run(name, 20, "IceNova", **inputs))
    expect("После траты заряда", run("BloodRage", 20, "IceNova", frenzySpent=True), BloodRageDamageIncreasedPct=20)
    no_event(run("BloodRage", 20, "IceNova", frenzySpent=False), "BloodRageDamageIncreasedPct")


def reflected_curse_and_mark(cases):
    doc = cases.build("SupportGemAtzirisAllure", "Despair")
    inactive = cases.evaluate(doc, enemyCursedByYou=False)
    no_event(inactive, "ElementalWeaknessPlayerReflected", "CursesIgnoringLimit")
    for order in ("первым", "вторым"):
        active = cases.evaluate(doc, enemyCursedByYou=True, enemyLevel=20)
        expect("Отражение " + order, active, ActiveCurses=2, CursesIgnoringLimit=1,
               FireResist=-49, ColdResist=-49, LightningResist=-49, ChaosResist=0,
               EnemyFireResist=-49, EnemyColdResist=-49, EnemyLightningResist=-49, EnemyChaosResist=-41)
        groups = doc.find(".//SkillSet")
        groups[:] = reversed(list(groups))
    doc = cases.build("SkillGemFreezingMark")
    expect("Стоимость метки", cases.evaluate(doc), FreezingMarkManaCost=42)
    doc.find(".//Skill").append(cases.build("SupportGemInspirationTwo").findall(".//Gem")[1])
    expect("Эффективность II", cases.evaluate(doc), FreezingMarkManaCost=25)


def queen_corpses(cases):
    doc = cases.build("SkillGemUniqueAtziriHerald", "FeastOfFlesh")
    inputs = dict(baseKills=5, nearbyCorpses=0, bloodLossOnKill=200, rotationSeconds=10)
    rare = cases.evaluate(doc, enemyRare=True, **inputs)
    expect("Редкие жертвы", rare, QueenHeraldCorpsesCreated=5, FeastCorpses=4, Group2Uses=4, CorpsesAfterRotation=1)
    normal = cases.evaluate(doc, enemyRare=False, **inputs)
    expect("Обычные жертвы", normal, QueenHeraldDestroyedCorpses=5, Group2Uses=0)
    no_event(normal, "FeastCorpses", "QueenHeraldCorpsesCreated")


def pact_cases(cases):
    doc = cases.build("SkillGemDarkPact")
    doc.find(".//Gem").set("quality", "20")
    # Шесть полных жертв по 155 и последняя в 70, затем шесть за счёт героя.
    mixed = audit(cases, doc, {"pactMinions": 1}, ["resource"])
    total = (6 * (18.5 + 155) + (18.5 + 70) + 6 * (18.5 + 218) * 2) * 1.07
    expect("Смена жертвы", mixed, DarkPactMinionLifeSpent=1000, DarkPactSelfLifeSpent=1308,
           DarkPactMinionUses=7, DarkPactSelfUses=6, DarkPactDeaths=1, FullDPS=total/10)
    hero = audit(cases, doc, {"pactMinions": 0}, ["resource"])
    expect("Здоровье героя", hero, DarkPactSelfUses=6, FullDPS=6*(18.5+218)*2*1.07/10)
    no_event(hero, "DarkPactMinionUses")
    config = doc.find(".//ConfigSet")
    config.remove(config.find("Input[@name='minionLifeBase']"))
    unknown = audit(cases, doc, {"pactMinions": 1}, ["missing"])
    no_event(unknown, "DarkPactSelfLifeSpent", "DarkPactMinionLifeSpent")


def terrain_cases(cases):
    doc = cases.build("SkillGemGalvanicField")
    charged = cases.evaluate(doc, critChance=0)
    expect("Поле и Цепь молний", charged, GalvanicSpheres=5, GalvanicReplaced=4,
           GalvanicBolts=10, GalvanicSecondaryHits=30, Group1Strikes=10)
    no_event(cases.evaluate(doc, enemyAilmentThreshold=10000), "GalvanicBolts", "GalvanicSpheres")
    skills = doc.find(".//SkillSet")
    skills.remove(skills.findall("Skill")[1])
    expect("Одно усиление", cases.evaluate(doc), FullDPS=0, Group1Strikes=0)
    doc.find(".//Gem").set("statSetIndex", "2")
    attached = cases.evaluate(doc, galvanicFieldAttached=True)
    expect("Прикреплённая сфера", attached, GalvanicBolts=13, Group1Uses=0, FullDPS=13*16.5/10)

    fungi = cases.build("SkillGemFungalTerrain")
    one = cases.evaluate(fungi)
    expect("Облака спор", one, FungalPlanted=60, FungalExplosions=9,
           DotActiveSeconds=8, FullDotDPS=3947/60*8/10)
    three = cases.evaluate(fungi, hazardsCrossed=3)
    expect("Пересечение облаков", three, FungalExplosions=27, FullDotDPS=one["FullDotDPS"])
    increases("Три взрыва", "FullDPS", one, three)
    no_event(cases.evaluate(fungi, hazardDelay=8), "FungalExplosions", "FullDPS")
    no_event(cases.evaluate(fungi, hazardDelay=4, hazardsCrossed=1), "FungalExplosions", "FullDPS")


def gale_cases(cases):
    doc = cases.build("SupportGemLundarasGale")
    key = "Group1TriggeredLundarasGalePlayer"
    no_event(cases.evaluate(doc, rotationSeconds=3), key+"Triggers")
    miss = cases.evaluate(doc, rotationSeconds=10, twisterContact=0)
    expect("Смерчи мимо цели", miss, LundaraTwisters=30, **{key+"Triggers": 6, key+"Strikes": 0})
    hit = cases.evaluate(doc, twisterContact=2)
    expect("Смерчи по цели", hit, **{key+"Strikes": 16, key+"FirstHitSeconds": 4.8, key+"Average": 61*1.07})
    increases("Урон смерчей", "FullDPS", miss, hit)
    for ground in (1, 2, 3):
        extra = cases.evaluate(doc, galeGround=ground)
        expect("Стихийная поверхность", extra, **{key+"Average": 61*1.5*1.07})
        increases("Стихийная поверхность", "FullDPS", hit, extra)
    expect("Один контакт", cases.evaluate(doc, twisterContact=.66), **{key+"Strikes": 5})


def support_choices(cases):
    doc = cases.build("SupportGemAmanamusTithe")
    low = cases.evaluate(doc, enemyLifePct=2)
    expect("Добивание", low, AmanamuModifiers=1, AmanamuActiveSeconds=9.3)
    no_event(cases.evaluate(doc, enemyLifePct=99), "AmanamuModifiers")
    expect("Срок свойства", cases.evaluate(doc, enemyLifePct=2, rotationSeconds=25), AmanamuActiveSeconds=20)

    doc = cases.build("SupportGemGambleshot")
    normal = cases.evaluate(doc, nearbyEnemies=0)
    for mode, targets in enumerate((32/3, 16, 8, 8)):
        stats = cases.evaluate(doc, nearbyEnemies=2, gambleshotResult=mode)
        expect("Выстрел наудачу", stats, GambleSecondaryTargets=targets, FullDPS=normal["FullDPS"])
        total = sum(stats[key] for key in ("GambleChains", "GamblePierces", "GambleForks"))
        expect("Один исход на снаряд", stats, Group1Strikes=total)


def revision_113(cases):
    pact_cases(cases)
    terrain_cases(cases)
    support_choices(cases)
    gale_cases(cases)
    leap = cases.build("SkillGemThunderousLeap")
    plain = cases.evaluate(leap)
    leap.find(".//Gem").set("quality", "20")
    ground = cases.evaluate(leap)
    expect("Грозовой скачок", ground, ThunderousLeapGrounds=1, ShockedGroundActiveSeconds=3.1)
    increases("Разряд земли", "FullDPS", plain, ground)
    off = cases.evaluate(leap, skipLeapDetonation=True)
    expect("Без детонации", off, FullDPS=plain["FullDPS"])
    no_event(off, "ThunderousLeapGrounds", "ShockedGroundActiveSeconds")
    slam = cases.build("SkillGemSuperchargedSlam")
    waves = cases.evaluate(slam, chainImpactOffset=3)
    expect("Вне начальной области", waves, Group1Uses=2, Group1Strikes=4, SuperchargedSlamWaves=4)
    no_event(cases.evaluate(slam, chainImpactOffset=4), "Group1Strikes", "FullDPS")


def main(engine, folder):
    client = Client(str(engine.resolve()))
    try:
        cases = Checks(client, folder)
        revision_113(cases)
        decay_herald(cases)
        plague_herald(cases)
        blood_herald(cases)
        queen_herald(cases)
        queen_corpses(cases)
        conditional_quality(cases)
        reflected_curse_and_mark(cases)
        spell_casters(cases)
        runes(cases, "SkillGem", 38)
        runes(cases, "SkillGemAscendancy", 19)
        combat_supports(cases)
        grounding_rod(cases)
        deadly_resolve(cases)
        stolen_modifiers(cases)
        event_quality(cases)
        persistent_buffs(cases)
        summoned_creatures(cases)
        siphon(cases)
        bastion(cases)
        orb(cases)
        regulation_damage(cases)
        regulation_timing(cases)
        regulation_storm(cases)
        barrier(cases)
        cyclone(cases, "cyclone.json")
        cyclone(cases, "arctic-cyclone.json")
        bloodstone(cases)
        hollow(cases)
    finally:
        client.p.stdin.close()
        client.p.wait(15)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("engine", type=Path)
    parser.add_argument("folder", type=Path)
    args = parser.parse_args()
    main(args.engine, args.folder)
