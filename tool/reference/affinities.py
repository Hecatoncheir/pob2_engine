"""Синтетические проверки каждого порога на двух наборах оружия через pob_audit."""
import argparse
import csv
import json
from pathlib import Path
import xml.etree.ElementTree as ET

from audit import Client

ROOT = Path(__file__).resolve().parents[2]
LINES = {
    'fire': '+10% to Fire Resistance', 'cold': '+10% to Cold Resistance',
    'lightning': '+10% to Lightning Resistance', 'chaos': '+10% to Chaos Resistance',
    'physical': '11% increased Physical Damage', 'minion': 'Minions deal 10% increased Damage',
    'life': '+10 to maximum Life', 'mana': '+10 to maximum Mana', 'armour': '10% increased Armour',
    'evasion': '10% increased Evasion Rating', 'energy_shield': '+10 to maximum Energy Shield',
    'critical': '10% increased Critical Hit Chance', 'speed': '10% increased Cast Speed',
    'aura': '10% increased Presence Area of Effect', 'attack': '10% increased Attack Speed',
    'caster': '10% increased Spell Damage', 'resistance': '+10% to Fire Resistance',
    'ailment': '10% chance to Shock', 'curse': '10% increased Area of Effect of Curses',
}
SLOTS = [('Ring 1', 'Iron Ring'), ('Ring 2', 'Gold Ring'), ('Amulet', 'Gold Amulet'),
         ('Helmet', 'Shabby Hood'), ('Body Armour', 'Leather Vest'), ('Boots', 'Rawhide Boots'),
         ('Belt', 'Rawhide Belt')]


def character(variant, weapon, count, swap=False):
    doc = ET.parse(ROOT / 'testdata/native/affinities/character.xml')
    items = doc.find('Items')
    slots = items.find('ItemSet')
    slots.set('weaponSet', str(weapon))
    ET.SubElement(items, 'Item', id='1').text = (
        "Rarity: UNIQUE\nPale Sovereign's Demand\nDiamond\n--------\nGrants " + variant['name'])
    line = LINES[variant['tag']]
    gear = SLOTS[:max(0, count - 1)]
    matching_weapon = 3 - weapon if swap or not count else weapon
    for i, (slot, base) in enumerate(gear + [('Weapon 1', 'Withered Wand'), ('Weapon 1 Swap', 'Withered Wand')], 2):
        matches = not slot.startswith('Weapon') or slot.endswith('Swap') == (matching_weapon == 2)
        # Две одинаковые метки на одном предмете дают один шаг.
        suffix = '\n' + line + '\n' + line if matches else ''
        ET.SubElement(items, 'Item', id=str(i)).text = 'Rarity: RARE\nSample\n' + base + '\n--------' + suffix
        ET.SubElement(slots, 'Slot', name=slot, itemId=str(i))
    return ET.tostring(doc.getroot(), encoding='unicode')


# Кроме выбора строк проверяем эффекты на конечных показателях контрольного персонажа.
FULL = {
    'Lesser Molten Affinity': {'FireResist': 72, 'FireResistMax': 76, 'HitDPS': 10.7},
    'Lesser Vitae Affinity': {'Life': 1200, 'LifeRecoupPct': 8, 'LifeRegenPerSecond': 2.4},
    'Lesser Anima Affinity': {'Mana': 580, 'ManaRegenPerSecond': 27.84},
    'Greater Molten Affinity': {'SkillLevelBonus': 1, 'FireAverage': 17.655},
    'Greater Arcana Affinity': {'SkillLevelBonus': 1, 'AffinityFreeCasts': 2},
}


def check(client, variant, weapon, count, swap):
    xml = character(variant, weapon, count, swap)
    n = count - int(swap)
    bonuses = variant['bonuses'][:n]
    expected = {'AffinityItems.' + variant['tag']: n,
                f"AffinityActive.{variant['tier']}.{variant['index']}": len(bonuses)}
    # У Орды, Приказа и Усиления один параметр встречается на двух ступенях.
    amounts = {}
    for step in bonuses:
        key = 'AffinityStat.' + step['stat']
        amounts[key] = amounts.get(key, 0) + step['value']
    expected.update(amounts)
    if n == len(variant['bonuses']):
        expected.update(FULL.get(variant['name'], {}))
    result = client.check(xml, expected)
    actual = {k: v for k, v in result['stats'].items() if k.startswith('AffinityStat.')}
    issues = [i['message'] for i in result.get('issues', []) if 'Sovereign' in i['message'] or 'родственного' in i['message']]
    if result['weaponSet'] != weapon or result['differences'] or actual != amounts or issues:
        raise ValueError((variant['name'], weapon, n, result['differences'], actual, result['issues'][:3]))
    return [variant['name'], weapon, n, len(bonuses), int(swap), result['input'], 'Пройдено']


def run(engine, output):
    variants = json.loads((ROOT / 'internal/domain/clientmeta/affinities.json').read_bytes())['variants']
    client = Client(str(engine.resolve()))
    total = 0
    try:
        with output.open('w', encoding='utf-8-sig', newline='') as stream:
            out = csv.writer(stream, delimiter=';')
            out.writerow(['Свойство', 'Набор', 'Предметов', 'Бонусов', 'Обратная смена', 'SHA-256 входных данных', 'Сверка'])
            for variant in variants:
                for weapon in (1, 2):
                    for count in range(len(variant['bonuses']) + 2):
                        out.writerow(check(client, variant, weapon, count, False))
                        total += 1
                    out.writerow(check(client, variant, weapon, len(variant['bonuses']), True))
                    total += 1
    finally:
        client.p.stdin.close()
        client.p.wait(15)
    print(f'Проверено через MCP {len(variants)} вариантов, {total} расчётов')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('engine', type=Path)
    parser.add_argument('report', type=Path)
    args = parser.parse_args()
    run(args.engine, args.report)
