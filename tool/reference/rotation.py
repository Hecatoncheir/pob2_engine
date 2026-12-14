"""Контроль одной группы за заданное время по параметрам PoB и снимку GGG."""
import json
import math
from pathlib import Path
import xml.etree.ElementTree as ET

ROOT = Path(__file__).parents[2] / "internal/domain/clientmeta"
SUPPORTED = {
    "RollingSlamPlayer": {2}, "ShieldWallPlayer": {1}, "VaultingImpactPlayer": {1},
    "FrostboltPlayer": {1}, "EssenceDrainPlayer": {1}, "FirestormPlayer": {1},
    "FlameWallPlayer": {1}, "FrostBombPlayer": {1}, "FrostWallPlayer": {1},
    "RaiseZombiePlayer": {1}, "EarthshatterPlayer": {1, 2},
}
EXTRA = {"RollingSlamPlayer": "RollingSlamSecondSlamPlayer", "EssenceDrainPlayer": "EssenceDrainDotPlayer"}
FIELDS = ("Time", "AverageDamage", "ManaUnreserved", "ManaRegen", "ManaCost", "Cooldown",
          "TotalDot", "IgniteDPS", "HitSpeed", "Duration", "MinionSpeed", "MinionDamage")


def candidate(tree):
    # Контроль только для одиночных умений без поддержек и особых условий.
    gems = tree.findall("Skills/SkillSet/Skill/Gem")
    if len(gems) != 1 or tree.findall("Config/ConfigSet/Input"):
        return None
    gem = gems[0]
    if gem.get("enabled") == "false" or tree.find("Skills/SkillSet/Skill").get("enabled") == "false":
        return None
    return gem.get("gemId")


def extra_part(tree, folder, index, actions, source):
    gem = tree.find("Skills/SkillSet/Skill/Gem")
    effect = gem.get("skillId")
    if effect not in EXTRA:
        return
    ids = [part["id"] for part in actions[source][0]["root"]["parts"]]
    number = str(ids.index(EXTRA[effect]) + 1)
    gem.set("statSetIndex", number)
    for entry in gem.findall("StatSetIndex"):
        gem.remove(entry)
    ET.SubElement(gem, "StatSetIndex", grantedEffect=effect, index=number)
    tree.write(folder / f"extra{index}.xml", encoding="utf-8")


def prepare(folder, inputs, names):
    actions = json.loads((ROOT / "actions.json").read_text())["actions"]
    single = {}
    for idx, name in enumerate(names):
        source = candidate(ET.parse(inputs / (name + ".xml")))
        if source is None:
            continue
        tree = ET.parse(folder / f"case{idx}.xml")
        gem = tree.find("Skills/SkillSet/Skill/Gem")
        effect = gem.get("skillId")
        if int(gem.get("statSetIndex", 1)) not in SUPPORTED.get(effect, set()):
            continue
        single[idx] = [source, effect]
        extra_part(tree, folder, idx, actions, source)
    (folder / "rotation.json").write_text(json.dumps(single))


def completed(seconds, cast, stats):
    # Затраты списываются в начале, урон засчитывается при завершении.
    if seconds < cast:
        return 0
    elapsed = seconds - cast
    uses = 1 + math.floor(elapsed / stats["Time"] + 1e-8)
    cost = stats["ManaCost"]
    if not cost:
        return uses
    if cost > stats["ManaUnreserved"]:
        return 0
    budget = stats["ManaUnreserved"] + stats["ManaRegen"] * elapsed
    return min(uses, math.floor(budget / cost + 1e-8))


def estimate(effect, seconds, cast, stats, extra, rules):
    active = max(0, seconds - cast)
    uses = completed(seconds, cast, stats)
    if not uses:
        return 0
    hit = stats["AverageDamage"]
    if effect == "RaiseZombiePlayer":
        if active > stats["Duration"]:
            return None
        return math.floor(active * stats["MinionSpeed"] + 1e-8) * stats["MinionDamage"] / seconds
    if effect == "FrostBombPlayer":
        wait = rules["base_skill_detonation_time"] / 1000
        uses = min(uses, completed(seconds - wait, cast, stats))
    if effect == "ShieldWallPlayer":
        slots = rules["base_number_of_shield_walls_allowed"]
        expired = completed(seconds - rules["base_skill_effect_duration"] / 1000, cast, stats)
        uses = max(uses - slots, expired)
    if effect == "RollingSlamPlayer":
        hit += extra["AverageDamage"]
    if effect in {"EssenceDrainPlayer", "FlameWallPlayer", "FirestormPlayer"}:
        # При паузах из-за нехватки маны непрерывное обновление области не гарантировано.
        if uses < 1 + math.floor(active / stats["Time"] + 1e-8):
            return None
    if effect == "EssenceDrainPlayer":
        return (hit * uses + active * extra["TotalDot"]) / seconds
    if effect == "FlameWallPlayer":
        return active * (stats["TotalDot"] + stats["IgniteDPS"]) / seconds
    if effect == "FirestormPlayer":
        rain = active - rules["firestorm_fall_time_ms"] / 1000
        if rain < 0:
            return 0
        pulses = 1 + math.floor(rain * stats["HitSpeed"] + 1e-8)
        return (pulses * hit + rain * stats["IgniteDPS"]) / seconds
    return uses * hit / seconds


def references(folder, rows, seconds):
    if not 1 <= seconds <= 120:
        raise ValueError("Длительность боя должна быть от 1 до 120 с")
    casts = json.loads((ROOT / "client.json").read_text())["casts"]
    actions = json.loads((ROOT / "actions.json").read_text())["actions"]
    result = {}
    for key, (source, effect) in json.loads((folder / "rotation.json").read_text()).items():
        idx = int(key)
        stats = rows["ACTION", idx]
        if effect == "FrostWallPlayer":
            # Внешний планировщик не знает, когда кристаллы разрушатся.
            continue
        extra = rows["EXTRA", idx] if effect in EXTRA else {}
        cast = casts[source] / 1000 if stats["Cooldown"] else stats["Time"]
        rules = actions[source][0]["root"]["parts"][0].get("stats", {})
        result[idx] = estimate(effect, seconds, cast, stats, extra, rules)
    return result
