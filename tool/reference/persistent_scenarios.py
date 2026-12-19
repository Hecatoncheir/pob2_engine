"""Парные проверки вестников, тотемов и поддержек на снимке GGG 27491293."""
import argparse
import csv
import math
import xml.etree.ElementTree as ET
from pathlib import Path

from chain_cases import grant_ward
from gems import Client
from support_scenarios import report, with_conditions


class Checks:
    def __init__(self, client, folder):
        self.client = client
        with (folder / "gems.csv").open(newline="") as stream:
            self.files = {r["ID"].split("/")[-1]: folder / "xml" / r["XML"] for r in csv.DictReader(stream)}

    def build(self, gem, extra=None):
        doc = ET.parse(self.files[gem]).getroot()
        if extra:
            skill = ET.parse(self.files["SkillGem" + extra]).find(".//Skill")
            doc.find(".//SkillSet").append(skill)
        return doc

    def evaluate(self, doc, **inputs):
        with_conditions(doc, inputs)
        stats, issues = report(self.client, doc)
        if issues:
            raise ValueError((doc.find(".//Gem").get("gemId"), inputs, issues))
        return stats


def expect(label, stats, **fields):
    for key, value in fields.items():
        if key not in stats or not math.isclose(stats[key], value, rel_tol=1e-8, abs_tol=1e-8):
            raise ValueError((label, key, value, stats.get(key)))
        print(label, key, stats[key], sep="\t")


def increases(label, key, before, after):
    low, high = before.get(key, 0), after.get(key, 0)
    if not high > low:
        raise ValueError((label, key, low, high))
    print(label, key, low, high, sep="\t")


def heralds(c):
    ice = c.build("SkillGemHeraldOfIce")
    expect("Лёд", c.evaluate(ice), DamagePerAttempt=15.75, FullDPS=3.15, CannotFreeze=1)
    expect("Без раскола", c.evaluate(ice, heraldShatters=0), FullDPS=0)
    communion = c.build("SupportGemAtzirisCommunion")
    expect("Резерв", c.evaluate(communion, campaignSpirit=0), LifeReserved=280, SpiritReserved=0)
    seraph = c.build("SupportGemSeraphsHeart")
    expect("Сопротивления", c.evaluate(seraph, fireHit=500), EstimatedFireHitTaken=410)
    declaration = c.build("SupportGemHerDeclaration")
    far = c.evaluate(declaration, presenceDistance=40)
    near = c.evaluate(declaration, presenceDistance=1)
    expect("Устрашение", near, DeclarationSeconds=4, FullDPS=far["FullDPS"]*1.04)
    infusion = c.build("SupportGemInfusion")
    skill = infusion.find(".//Skill")
    ice = c.build("SkillGemHeraldOfIce")
    ice.find(".//Skill").append(skill[1])
    expect("Взрыв без бонуса", c.evaluate(ice), FullDPS=3.15)
    if not skill[0].get("gemId").endswith("/SkillGemHeraldOfBlood"):
        raise ValueError("Для проверки кровотечения нужен Вестник крови")
    expect("Кровотечение", c.evaluate(infusion), HeraldBloodMagnitude=20)
    skill[1].set("enabled", "false")
    expect("Без усиления", c.evaluate(infusion), HeraldBloodMagnitude=16)


def resources(c):
    for name, pct in [("Mysticism", 15), ("MysticismTwo", 20)]:
        doc = c.build("SupportGem" + name, "IceNova")
        base = c.evaluate(doc)
        doc.find("Items/Item").text += "\n+500 to maximum Energy Shield"
        boosted = c.evaluate(doc)
        expect(name, boosted, MysticismShieldSpent=base["RotationManaSpent"], RotationManaSpent=0,
               Group2DPS=base["Group2DPS"]*(1+pct/100))
    runes = c.build("SupportGemHealingRunes")
    grant_ward(runes)
    expect("Два раненых", c.evaluate(runes, injuredAllies=2), HealingRunesWardSpent=22.8, HealingRunesPerAlly=22.8)
    expect("До первого импульса", c.evaluate(runes, rotationSeconds=4), HealingRunesWardSpent=0)
    air = c.build("SupportGemAtmosphericMana", "LightningWarp")
    air.findall(".//Skill")[1][0].set("level", "20")
    item = air.find("Items/Item")
    item.text = item.text.replace("+150 to maximum Mana", "+1 to maximum Mana")
    expect("До порога", c.evaluate(air, initialMana=254), AtmosphericManaActivations=1, AtmosphericManaSaved=332)
    expect("Уже мало маны", c.evaluate(air, initialMana=100), AtmosphericManaActivations=0, AtmosphericManaSaved=0)
    for name in ("PuppetMaster", "PuppetMasterTwo"):
        doc = c.build("SupportGem" + name, "SkeletalWarrior")
        before = c.evaluate(doc)
        after = c.evaluate(doc, minionRevivals=10)
        increases(name, "Group2DPS", before, after)


def totems(c):
    doc = c.build("SkillGemDarkEffigy")
    expect("Снаряд", c.evaluate(doc), DamagePerAttempt=26.215, TotemVolleys=7, FullDPS=18.3505)
    expect("Два эффекта", c.evaluate(doc, effigyChaosDebuffs=2), FullDPS=36.701)
    expect("Вне радиуса", c.evaluate(doc, totemTargetDistance=13), FullDPS=0)
    hardy = c.build("SupportGemHardyTotemsThree")
    near = c.evaluate(hardy, baseTotemLife=1200, totemDeathAfter=3)
    far = c.evaluate(hardy, totemTargetDistance=4)
    expect("Гибель тотема", near, TotemMaximumLife=1500, TotemDeaths=2)
    expect("Вне взрыва", far, TotemDeathDPS=0, FullDPS=near["FullDPS"]-near["TotemDeathDPS"])
    for name, key in [("Blood", "RotationLifeLeechGenerated"), ("Mana", "RotationManaLeechGenerated"),
                      ("Anger", "Group2DPS")]:
        doc = c.build("SupportGemFontof" + name, "LightningArrow")
        ET.SubElement(doc.find("Items"), "Item", id="2").text = "Shortbow"
        ET.SubElement(doc.find("Items/ItemSet"), "Slot", name="Weapon 1", itemId="2")
        out = c.evaluate(doc, totemDistance=4.01, initialLife=15, initialMana=50)
        inside = c.evaluate(doc, totemDistance=4)
        increases(name, key, out, inside)
        expect(name, inside, Group1DPS=out["Group1DPS"], **{"FontOf"+name+"ActiveSeconds": 8})


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("engine", type=Path)
    parser.add_argument("folder", type=Path)
    args = parser.parse_args()
    client = Client(str(args.engine.resolve()))
    try:
        cases = Checks(client, args.folder)
        heralds(cases)
        resources(cases)
        totems(cases)
    finally:
        client.p.stdin.close()
        client.p.wait(15)
