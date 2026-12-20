"""Проверка 27 прежних пропусков. Урон проверяется у нужной группы, а не у всей сборки."""
import argparse
import csv
import math
from pathlib import Path
import xml.etree.ElementTree as ET

from gems import Client, ROOT, check
from support_scenarios import with_conditions

# В контрольном документе отсутствует ровно одно условие применения.
CONTROL = {
    "SkeletalFrostMage": {"minionLifetime": 0.1},
    "SkeletalStormMage": {"minionLifetime": 0.1},
    "SkeletalArsonist": {"minionLifetime": 0.1},
    "AzmerianWolf": {"minionLifetime": 0.1},
    "AscendancySummonInfernalHound": {"minionLifetime": 0.1, "minionTravelSeconds": 1},
    "SpiralingConspiracy": {"minionTravelSeconds": 11},
    "AscendancySupportingFire": {"minionSpecial": False},
    "AscendancySummonFireDjinn": {"minionLifetime": 0.1},
    "AscendancySummonSandDjinn": {"minionSpecial": False},
    "AscendancyCorpseBeetles": {"corpseBeetles": 0},
    "BlackPowderBlitz": {"dodgeRollsPerSecond": 0},
    "WolfPounce": {"rotationSeconds": 0.1},
    "BloodhoundsMark": {"enemyHeavyStunSeconds": 0},
    "AncestralCry": {"initialGlory": 0},
    "IceTippedArrows": {"rotationSeconds": 2},
    "TheStarsAnswer": {"initialMana": 0},
    "AscendancyApocalypse": {"initialGlory": 0},
    "AscendancyBloodstalker": {"preyKillSeconds": 0},
    "CulturalBannerMaraketh": {"bannerCrossed": False},
    "CulturalBannerKarui": {"initialGlory": 0},
    "CulturalBannerVaal": {"initialGlory": 0},
    "CulturalBannerKalguur": {"runeContact": False},
    "SummonSpiritOfNgamahu": {"ancestralFireSpell": False},
    "Nightmare": {"initialGlory": 0},
    "Duplicity": {"incomingInterval": 20},
    "WeaverTrap": {"trapDelay": 20},
    "SpiritsOfSolerai": {"rotationSeconds": 1},
}


def selected():
    with (ROOT / "tool/reference/gems-7.10.csv").open() as source:
        for row in csv.DictReader(source):
            key = row["ID"].split("SkillGem")[-1]
            if key in CONTROL:
                if float(row["FullDPS"] or 0) != 0:
                    raise ValueError(f"{key} — изменена исходная выборка")
                yield key, row


def verify(client, xml, key):
    doc = ET.fromstring(xml)
    active, issues = check(client, xml)
    if key == "AscendancySummonFireDjinn":
        # Взмах вызывается попаданиями героя независимо от приказа на взрыв.
        passive = ET.fromstring(xml)
        with_conditions(passive, {"minionSpecial": False})
        basic, _ = check(client, ET.tostring(passive, encoding="unicode"))
        if basic.get("DjinnFireExposureHits", 0) <= 0 or basic.get("Group1LivingBombFireDjinnDPS", 0) != 0:
            raise ValueError("Удары джинна без приказа должны накладывать восприимчивость без взрыва")
        if active.get("Group1LivingBombFireDjinnDPS", 0) <= 0:
            raise ValueError("Приказ не вызвал взрыв джинна")
    with_conditions(doc, CONTROL[key])
    disabled, _ = check(client, ET.tostring(doc, encoding="unicode"))
    old, new = disabled.get("Group1DPS", 0), active.get("Group1DPS", 0)
    if old != 0 or new <= 0 or not math.isfinite(new):
        raise ValueError(f"{key} — контроль {old}, опыт {new}, {issues}")
    return old, new


def run(engine, folder):
    client = Client(str(engine.resolve()))
    try:
        cases = dict(selected())
        if len(cases) != 27:
            raise ValueError("Неполная выборка")
        for key, row in cases.items():
            xml = (folder / "xml" / row["XML"]).read_text()
            if ET.fromstring(xml).find(".//Gem").get("gemId") != row["ID"]:
                raise ValueError("Изменился порядок каталога")
            print(key, *verify(client, xml, key), sep="\t")
    finally:
        client.p.stdin.close()
        client.p.wait(15)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("engine", type=Path)
    parser.add_argument("folder", type=Path)
    options = parser.parse_args()
    run(options.engine, options.folder)
