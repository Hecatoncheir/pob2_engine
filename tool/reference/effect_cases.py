"""Контрольные пары для снимка 27491293. Меняется только enabled проверяемого камня."""

import csv
import math
import json
from pathlib import Path
import xml.etree.ElementTree as ET

# Десятый уровень и условия из gems.build. Длительности в секундах.
ACTIVE = {
    "AscendancyInevitableAgony": ("AgonyDuration", 12),
    "Blasphemy": ("FlammabilityPlayerMagnitude", 14),
    "AscendancyMeditate": ("MeditationShieldRecovered", 150),
    "TemporalChains": ("TemporalChainsPlayerDuration", 8.4),
    "Enfeeble": ("EnfeeblePlayerDuration", 8.4),
    "Despair": ("DespairPlayerDuration", 8.4),
    "ElementalWeakness": ("ElementalWeaknessPlayerDuration", 8.4),
    "Vulnerability": ("VulnerabilityPlayerDuration", 8.4),
    "Flammability": ("FlammabilityPlayerDuration", 6.6),
    "Hypothermia": ("HypothermiaPlayerDuration", 6.6),
    "Conductivity": ("ConductivityPlayerDuration", 6.6),
    "SnipersMark": ("SkillEffectSeconds", 8),
    "Discipline": ("DisciplinePlayerEnergyShield", 104),
    "ArcticArmour": ("ArcticStageLimit", 3),
    "PurityOfFire": ("FireResist", 31),
    "PurityOfIce": ("ColdResist", 31),
    "PurityOfLightning": ("LightningResist", 31),
    "Impurity": ("ChaosResist", 19),
    "Transience": ("TransiencePlayerCooldownRecovery", 12),
    "Warmth": ("WarmthPlayerLifeRecoup", 25),
    "Barrage": ("BaseCooldown", 2),
    "HeraldOfAsh": ("HeraldOverkillThresholdPct", 20),
    "UniqueHeraldOfAsh": ("HeraldOverkillThresholdPct", 20),
    "Wither": ("WitherFinalStacks", 10),
    "SigilOfPower": ("SigilSpellMorePct", 12),
    "SigilOfLife": ("SigilDefenceMorePct", 12),
    "StaffConsecrate": ("ConsecrateLifeRegenPct", 5.9),
    "LingeringIllusion": ("ChainAction1Duration", 3),
    "GhostDance": ("GhostShroudInterval", 11.1),
    "ManaRemnants": ("ManaPerRemnant", 120),
    "WindDancer": ("WindDamagePct", 41),
    "GrimFeast": ("ChainAction1Cooldown", 1),
    "ManaDrain": ("ManaDrainBase", 144),
    "Blink": ("BlinkCooldown", 4),
    "Malice": ("MaliceInterval", 0.61),
    "AscendancySummonWaterDjinn": ("MinionCommandManaCost", 25),
    "AscendancyCommandWaterDjinnESRecharge": ("WaterRechargePct", 10),
    "AscendancyTimeFreeze": ("TimeStoppedSeconds", 3),
    "AscendancyEncasedInJade": ("JadeAbsorbed", 200),
    "FreezingMark": ("FreezingMarkBuildupPct", 30),
    "TimeOfNeed": ("TimeOfNeedHeal", 166),
    "Attrition": ("AttritionCullAfter", 36),
    "ElementalConflux": ("ConfluxPeriod", 8),
    "ChargeInfusion": ("ChargeRegulationDefenceMorePct", 17),
    "OverwhelmingPresence": ("EnemyAilmentThresholdMultiplier", 0.81),
    "AlchemistsBoon": ("AllyFlaskRecoveryPct", 24),
    "Archmage": ("ArchmageGainPct", 32),
    "Berserk": ("BerserkLossPerRage", 1.41),
    "HeraldOfBlood": ("HeraldBloodExplosionPct", 15),
    "WitheringPresence": ("WitheringPresenceInterval", 1.62),
    "UniqueWitheringPresence": ("WitheringPresenceInterval", 1.62),
    "UniqueWitheringPresence2": ("WitheringPresenceInterval", 1.62),
    "CombatFrenzy": ("CombatFrenzyCooldown", 7.1),
    "UniqueBreachLightningBolt": ("LightningAverage", 79.2),
    "TameBeast": ("BeastHinderPct", 30),
    "Convalescence": ("ChainAction1Duration", 3.45),
    "HeartOfIce": ("HeartOfIceActive", 1),
    "FeastOfFlesh": ("FeastLifeRestored", 540),
    "AscendancyCommandWaterDjinnOasis": ("OasisChargesPerFlask", 3),
    "EternalRage": ("RageRegenPerSecond", 2.5),
    "Barkskin": ("BarkskinWindow", 6),
    "AscendancyVirtuousBarrier": ("MoteGainInterval", 1.775),
    "OakswornFlame": ("OakswornGainFirePct", 40),
    "HollowShell": ("HollowShellGuardSeconds", 8.8),
    "AnimusExchange": ("AnimusLifeSpent", 1176),
    "StoneWard": ("ChainGuardAbsorbed", 150),
    "LiguriumSelfSacrificePlayer": ("SelfSacrificedLife", 564),
    "Shroud": ("ShadeLife", 497),
    "BloodRage": ("BloodRageConsumed", 25),
    "BastionOfLight": ("BastionDuration", 8),
    "JaggedEdge": ("JaggedEdgeLimit", 11),
    "AscendancyScapegoat": ("ScapegoatShadeDuration", 6),
    "AscendancyBloodOfTheArena": ("ArenaBloodConsumeLeechPct", 15),
}

# Умение, проверяемый показатель и знак изменения, условия, вспомогательные поддержки.
SUPPORT = {
    "Overchannel": ("Bonestorm", "+OverchannelBoostedHits", {}, []),
    "OisinsOath": ("LightningArrow", "+RotationManaLeechGenerated", {}, []),
    "ArcaneTempoThree": ("Arc", "-CycleSeconds", {"spellsEight": 3}, []),
    "VilentasPropulsion": ("Fireball", "+ProjectileSpeedPct", {}, ["ArcaneTempo"]),
    "IceBite": ("IceNova", "+IceBiteMagnitude", {"freezeThreshold": 40, "enemyUnique": True}, []),
    "IceBiteTwo": ("IceNova", "+IceBiteMagnitude", {"freezeThreshold": 40, "enemyUnique": True}, []),
    "Immolate": ("MoltenBlast", "-IgniteDPS", {}, []),
    "LastingShock": ("Arc", "+ShockDuration", {}, []),
    "ArcaneSurge": ("OrbOfStorms", "+ArcaneSurgeExpectedSeconds", {}, []),
    "WitheringTouch": ("Arc", "+ExpectedWitheredStacks", {"enemyAilmentThreshold": 100}, ["ChaosInfusion"]),
    "FeedingFrenzy": ("SkeletalReaver", "+MinionAverageDamage", {}, []),
    "FeedingFrenzyTwo": ("SkeletalReaver", "+MinionAverageDamage", {}, []),
    "MeatShield": ("SkeletalReaver", "-MinionAverageDamage", {}, []),
    "MeatShieldTwo": ("SkeletalReaver", "-MinionAverageDamage", {}, []),
    "Overcharge": ("Arc", "+ShockTakenPct", {}, []),
    "FastForward": ("FrostBomb", "-BombExposureSeconds", {}, []),
    "FastForwardTwo": ("FrostBomb", "-BombExposureSeconds", {}, []),
    "PersistenceThree": ("IceNova", "+SkillEffectSeconds", {}, []),
    "PerpetualCharge": ("FallingThunder", "+PowerChargesSaved", {"powerCharges": 3, "powerChargeRate": 3, "nearbyCorpses": 5}, []),
    "Stormfire": ("Arc", "+StormfireDPS", {"enemyAilmentThreshold": 100, "shockChance": 100}, ["FireInfusion"]),
    "Infusion": ("HeraldOfBlood", "+HeraldBloodMagnitude", {}, []),
    "Bounty": ("Arc", "+CharmBonusChargesOnKill", {"baseKills": 5}, []),
    "BreakEndurance": ("ArmourBreaker", "+EnduranceChargesGained", {"enemyArmour": 100, "enemyPower": 10}, []),
    "LifeDrain": ("KillingPalm", "+RotationLifeRestored", {"enemyLifePct": 3, "initialMana": 200, "initialLife": 400}, []),
    "SoulDrain": ("KillingPalm", "+RotationManaRestored", {"enemyLifePct": 3, "initialMana": 200, "initialLife": 400}, []),
    "Innervate": ("Arc", "-ShockChancePerAttempt", {}, []),
    "Comorbidity": ("GasArrow", "-PoisonDuration", {}, []),
    "Demolisher": ("ArmourBreaker", "+ArmourBreakPerHit", {}, []),
    "DemolisherTwo": ("ArmourBreaker", "+ArmourBreakPerHit", {}, []),
    "MinionMastery": ("SkeletalReaver", "+MinionBaseHit", {}, []),
    "IntenseAgony": ("Contagion", "-Duration", {}, []),
    "DrainAilments": ("Contagion", "+DotDPS", {"consumedAilment": True}, []),
    "Rupture": ("Rake", "+AggravatedBleedPct", {"enemyHeavyStunned": True}, []),
    "CullingStrike": ("Perforate", "+CullThresholdPct", {"enemyLifePct": 2, "enemyRare": True}, []),
    "CullingStrikeTwo": ("Perforate", "+CullThresholdPct", {"enemyLifePct": 2, "enemyRare": True}, []),
    "Splinter": ("ArmourBreaker", "+EnduranceChargesGained", {"enemyArmour": 100, "enemyPower": 10}, []),
    "BreakPosture": ("ArmourBreaker", "+DazeApplications", {}, []),
    "FreshClip": ("ExplosiveShot", "+HitDPS", {"boltsReloadedEight": 4, "boltsReloadedFour": 3}, []),
    "FreshClipTwo": ("ExplosiveShot", "+HitDPS", {"boltsReloadedEight": 4, "boltsReloadedFour": 3}, []),
    "StripAway": ("FrostBomb", "+BombExposurePct", {}, []),
    "Leverage": ("IceNova", "+CritChance", {"enemyFrozen": True}, []),
    "Potential": ("Perforate", "+PowerChargesSpent", {"frenzyCharges": 3, "powerCharges": 3}, []),
    "Ferocity": ("Perforate", "+FrenzyChargesSpent", {"frenzyCharges": 3, "powerCharges": 3}, []),
    "Bidding": ("SkeletalSniper", "+MinionSpecialDPS", {"minionSpecial": True}, []),
    "BiddingTwo": ("SkeletalSniper", "+MinionSpecialDPS", {"minionSpecial": True}, []),
    "BiddingThree": ("SkeletalSniper", "+MinionCommands", {"minionSpecial": True}, []),
    "Steadfast": ("Incinerate", "+StunThresholdDuringAction", {"channelling": True}, []),
    "SteadfastTwo": ("Incinerate", "+AilmentThresholdDuringAction", {"channelling": True}, []),
    "Stormchain": ("Arc", "-ShockDuration", {}, []),
    "Embitter": ("Perforate", "+ColdAverage", {}, ["FireInfusion"]),
    "AbidingHex": ("Flammability", "+FlammabilityPlayerDuration", {"powerCharges": 2, "chargedCurse": True}, []),
    "CrazedMinions": ("SkeletalReaver", "+MinionAverageDamage", {"minionsRevivedRecently": True}, []),
    "Rally": ("Perforate", "+EnduranceChargesSpent", {"enduranceCharges": 3}, []),
    "Acrimony": ("Contagion", "+DotDPS", {}, []),
    "Malady": ("Rake", "+PoisonChancePerAttempt", {}, []),
    "Dazzle": ("Perforate", "+ExpectedAttackHits", {"enemyDazed": True, "hitChance": 65}, []),
    "Desperation": ("Perforate", "-ManaCost", {"surrounded": True}, []),
    "Defy": ("Perforate", "+PhysicalAverage", {"surrounded": True}, []),
    "DefyTwo": ("Perforate", "+PhysicalAverage", {"surrounded": True}, []),
    "Muster": ("SkeletalReaver", "+MinionAverageDamage", {"persistentUndeadTypes": 3}, []),
    "Rime": ("FangsOfFrost", "+FreezeMultiplier", {"enemyOnChilledGround": True, "freezeThreshold": 60}, []),
    "Retort": ("Perforate", "+FrenzyChargesGained", {"enemyParried": True}, []),
    "Twofold": ("RaiseZombie", "+FullDPS", {"powerCharges": 3, "powerChargeRate": 3, "nearbyCorpses": 20, "empoweredZombies": 2, "minionLifetime": 3}, []),
    "UnerringPower": ("Perforate", "+Accuracy", {"empoweredAttack": True}, []),
    "Undermine": ("Perforate", "+MaimArmourBreak", {"enemyMaimed": True, "enemyArmour": 1000}, []),
    "Inhibitor": ("Arc", "+FullDPS", {"powerCharges": 2}, []),
    "StaticShocks": ("OrbOfStorms", "+StaticShocksDPS", {}, []),
    "EnduringImpact": ("ArmourBreaker", "+EnduranceChargesGained", {"enemyHeavyStunThreshold": 10, "enemyPower": 10}, []),
    "EnduringImpactTwo": ("ArmourBreaker", "+EnduranceChargesGained", {"enemyHeavyStunThreshold": 10, "enemyPower": 10}, []),
    "UhtredsOmen": ("Fireball", "+EffectiveGemLevel", {}, ["ArcaneTempo"]),
    "UhtredsAugury": ("Fireball", "+EffectiveGemLevel", {}, ["ArcaneTempo", "ControlledDestruction"]),
    "TacatisIre": ("GasArrow", "-PoisonDuration", {"currentRage": 15}, []),
    "ThrillOfTheKill": ("KillingPalm", "+ThrillMagnitude", {"enemyShocked": True, "enemyLifePct": 2}, []),
    "ThrillOfTheKillTwo": ("KillingPalm", "+ThrillMagnitude", {"enemyShocked": True, "enemyLifePct": 2}, []),
    "OpeningMove": ("ShieldCharge", "+DazeApplications", {"enemyFullLife": True}, []),
    "DeadlyCurrent": ("Arc", "+DeadlyCurrentNearbyHits", {"nearbyDrenchedEnemies": 3, "shockChance": 100}, []),
    "ControlledHazard": ("WeaverTrap", "+TrapsWaiting", {}, []),
    "PracticalMagic": ("ArmourBreaker", "+PracticalMagicMagnitude", {"enemyHeavyStunThreshold": 10, "enemyPower": 10}, []),
    "PracticalMagicTwo": ("ArmourBreaker", "+PracticalMagicMagnitude", {"enemyHeavyStunThreshold": 10, "enemyPower": 10}, []),
    "BlazingCritical": ("Incinerate", "+BlazingCriticalMagnitude", {}, []),
    "ConcussiveSpells": ("Bonestorm", "+DazeApplications", {}, []),
    "SharpenedBlades": ("Perforate", "+HonedEdgePeak", {"dismemberKills": 4}, []),
    "BloodRage": ("Perforate", "+RotationRageRestored", {"enemyBleeding": True}, []),
    "NgamahusFire": ("Fireball", "+EnduranceChargesSpent", {"enduranceCharges": 3}, []),
    "FrenzyOnDismember": ("Perforate", "+FrenzyChargesGained", {"dismemberKills": 4}, []),
    "SandCoated": ("Perforate", "+SandIngrainedConsumed", {"enemyBlinded": True, "baseKills": 4}, []),
    "MinionMeleeSplash": ("SkeletalReaver", "+MinionSplashRadiusMetres", {}, []),
    "MinionMeleeSplashTwo": ("SkeletalReaver", "+MinionSplashRadiusMetres", {}, []),
}


def case_name(gem):
    # Уникальные варианты и обычные камни могут иметь разные параметры.
    return gem["id"].rsplit("/", 1)[-1].replace("SupportGem" if gem["support"] else "SkillGem", "", 1)


UNOBTAINABLE = json.loads(
    (Path(__file__).resolve().parents[2] / "internal/gamedata/unobtainable.json").read_text(encoding="utf-8")
)["gems"]


def unavailable(gem):
    name = gem["name"]
    return (gem.get("id") in UNOBTAINABLE or name in {"Coming Soon", "Removed Skill"}
            or gem.get("description", "").strip() == "Disabled, does nothing."
            or "[DNT" in (name + gem.get("ru", "")).upper()
            or gem.get("description", "").lstrip().startswith("DNT-UNUSED"))


def prepare(doc, skill, support, insert):
    if skill == "Attrition":
        ET.SubElement(doc.find(".//ConfigSet"), "Input", name="enemyRare", boolean="true")
    if skill == "ManaDrain":
        ET.SubElement(doc.find(".//ConfigSet"), "Input", name="initialMana", number="100")
    if support not in SUPPORT:
        return
    main, _, conditions, extra = SUPPORT[support]
    if main != skill:
        raise ValueError(f"{support} требует контрольной пары с {main}, выбрано {skill}")
    if support == "OisinsOath":
        doc.find(".//Item").text += "\n5% of Physical Attack Damage Leeched as Mana"
    for other in extra:
        insert(doc, other)
    config = doc.find(".//ConfigSet")
    for name, value in conditions.items():
        for old in config.findall(f"Input[@name='{name}']"):
            config.remove(old)
        attrs = {"boolean": "true"} if value is True else {"number": str(value)}
        ET.SubElement(config, "Input", name=name, **attrs)


def control(xml):
    doc = ET.fromstring(xml)
    doc.find(".//Gem").set("enabled", "false")
    return ET.tostring(doc, encoding="unicode")


def compare(gem, on, off):
    """Проверяем содержательный эффект и его направление. Затраты сами по себе не доказывают работу поддержки."""
    name = case_name(gem)
    stats, issues = on
    old, before = off
    if unavailable(gem):
        if not any(i["code"] == "unavailable" and gem["id"] in i["message"] for i in issues):
            raise ValueError(f"Нет диагностики служебной записи {name}")
        if stats != old:
            raise ValueError(f"Служебная запись изменила расчёт {name}")
        label = "Нельзя получить" if gem["id"] in UNOBTAINABLE else "Служебная запись"
        return [label, "Изменённых показателей", 0, 0]
    if gem["support"]:
        _, signed, _, _ = SUPPORT[name]
        metric = signed[1:]
        actual, previous = stats.get(metric, 0), old.get(metric, 0)
        valid = actual > previous if signed[0] == "+" else actual < previous
        expected = signed[0]
    else:
        metric, expected = ACTIVE[name]
        actual, previous = stats.get(metric, 0), old.get(metric, 0)
        valid = math.isclose(actual, expected, abs_tol=1e-8) and not math.isclose(actual, previous)
    if not valid or issues or before:
        raise ValueError(f"{name}, {metric} {previous} → {actual}, ожидалось {expected}, {issues or before}")
    return [expected, metric, previous, actual]


def verify(rows, results, controls, out):
    missing = UNOBTAINABLE.keys() - rows.keys()
    if missing:
        raise ValueError(f"В снимке нет исключённых камней. Проверьте перечень GGG: {sorted(missing)}")
    failures = []
    with (out / "effects.csv").open("w", encoding="utf-8-sig", newline="") as stream:
        writer = csv.writer(stream)
        writer.writerow(["Номер", "ID", "Критерий", "Показатель", "Выключен", "Включён"])
        for i, (key, gem) in enumerate(rows.items(), 1):
            if not selected(gem):
                continue
            off = controls[key if gem["support"] else (key, "off")]
            try:
                writer.writerow([i, key, *compare(gem, results[key], off)])
            except ValueError as error:
                failures.append(str(error))
    if failures:
        raise ValueError("\n".join(failures))


def selected(gem):
    cases = SUPPORT if gem["support"] else ACTIVE
    return unavailable(gem) or case_name(gem) in cases
