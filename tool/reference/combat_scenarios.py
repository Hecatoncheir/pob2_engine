"""Проверка ротации «Огненного шара» и «Перфорации» на сборках каталога MCP."""
import argparse
import json
from pathlib import Path

from gems import Client
from persistent_scenarios import Checks, expect, increases
from support_scenarios import report


def numeric(c):
    fixture = Path(__file__).resolve().parents[2] / "testdata/native/combat-supports.json"
    cases = json.loads(fixture.read_text(encoding="utf-8"))["cases"]
    for index, case in enumerate(cases, 1):
        gem = case["gem"]
        stats = c.evaluate(c.build(gem), **case.get("inputs", {}))
        expect(f"{index}.{gem}", stats, **case["expected"])


def resources(c):
    shield = c.build("SupportGemDerange")
    helmet = shield.find("Items/Item")
    helmet.text = helmet.text.replace("\n+500 to maximum Energy Shield", "")
    ward = c.build("SupportGemScouringFlame")
    ward.find("Tree/Spec").set("nodes", "44683")
    for doc, key in [(shield, "DerangeShieldMisses"), (ward, "SkillWardMisses")]:
        stats, issues = report(c.client, doc)
        if issues != ["resource"]:
            raise ValueError((key, issues))
        expect(key, stats, FullDPS=0, Group1Uses=0, RotationManaSpent=0, **{key: 9})


def infusions(c):
    base = c.evaluate(c.build("SkillGemFireball"))
    gem = c.build("SkillGemFireball")
    gem.find(".//Gem").set("quality", "20")
    quality = c.evaluate(gem, fireInfusions=2, fireboltHits=1)
    expect("Качество 20", quality, QualityExtraPairChance=10, ExpectedExtraSpellProjectiles=0.2,
           FireboltsLaunched=24, FireboltHits=2)
    ring = c.evaluate(c.build("SkillGemFireball"), fireInfusions=2, fireboltHits=0)
    expect("Кольцо мимо цели", ring, FullDPS=base["FullDPS"], FireboltsLaunched=24,
           Group1FireballSecondaryProjectilePlayerStrikes=0)
    for skip, delay in [(True, 0), (False, 8)]:
        doc = c.build("SupportGemRunicExtraction")
        stats = c.evaluate(doc, baseKills=8, fireboltHits=1, skipRemnants=skip, pickupDelay=delay)
        expect(f"Нет подбора {delay}", stats, FullDPS=base["FullDPS"])


def kills(c):
    doc = c.build("SupportGemCombustion")
    outside = c.evaluate(doc, baseKills=2, enemyIgnited=True)
    own = c.evaluate(doc, baseKills=2, enemyIgnited=True, killsIgnitedBySkill=True)
    increases("Собственный поджог", "FullDPS", outside, own)
    expect("Прибавка огня", own, FieryDemiseSeconds=10-1/1.625)
    doc = c.build("SupportGemRip")
    doc.find("Items/Item").text += "\nRegenerate 20 Life per second"
    config = dict(baseKills=3, enemyBleeding=True, initialLife=10)
    idle = c.evaluate(doc, skipRemnants=True, **config)
    active = c.evaluate(doc, skipRemnants=False, **config)
    expect("Сгустки пропущены", idle, BloodDropsGenerated=3, RotationLifeRegenerated=200)
    expect("Сгустки подобраны", active, BloodDropsCollected=3,
           RotationLifeRegenerated=200+2*(10-1/1.625))


def waves(c):
    impact = c.evaluate(c.build("SupportGemImpactShockwave"))
    base = c.evaluate(c.build("SkillGemPerforate"), enemyHeavyStunThreshold=25)
    expect("Волна не бьёт ту же цель", impact, FullDPS=base["FullDPS"])


def disk(c):
    config = dict(perforateReadied=True, onSandStance=True, sandDiskContactSeconds=0.4)
    base = c.evaluate(c.build("SkillGemPerforate"), **config)
    charged = c.evaluate(c.build("SupportGemSandstorm"), **config)
    increases("Диск с молнией", "FullDPS", base, charged)
    expect("Диск с молнией", charged, Group1SandDiskHits=3)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("engine", type=Path)
    parser.add_argument("folder", type=Path)
    args = parser.parse_args()
    client = Client(str(args.engine.resolve()))
    try:
        cases = Checks(client, args.folder)
        numeric(cases)
        resources(cases)
        infusions(cases)
        kills(cases)
        waves(cases)
        disk(cases)
    finally:
        client.p.stdin.close()
        client.p.wait(15)
