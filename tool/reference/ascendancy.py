"""Проверка вариантов восхождения на копиях синтетических сборок через MCP."""
import json
import math
import sys
import xml.etree.ElementTree as ET
from pathlib import Path

from audit import Client

FIXTURE = Path(__file__).resolve().parents[2] / 'testdata/native/ascendancy.json'


def variant(folder, case, version):
    root = ET.parse(folder / (case['build'] + '.xml')).getroot()
    tree = root.find('Tree/Spec')
    if tree.get('treeVersion') != version:
        raise ValueError('Изменилась версия дерева')
    if 'masteries' in case:
        for index, node in case['masteries'].items():
            ET.SubElement(tree, 'WeaponSet' + index, nodes=str(node))
        root.find('Items/ItemSet').set('useThirdWeaponSet', 'true')
    if 'chest' in case:
        slot = root.find("Items/ItemSet/Slot[@name='Body Armour']")
        item = root.find(f"Items/Item[@id='{slot.get('itemId')}']")
        item.text = 'Rarity: NORMAL\n' + case['chest']
    if case.get('skill') == 'Life Remnants':
        group = ET.SubElement(root.find('Skills/SkillSet'), 'Skill', enabled='true',
                              includeInFullDPS='true', mainActiveSkill='1')
        gem = 'Metadata/Items/Gem/SkillGemAscendancyLifeRemnants'
        ET.SubElement(group, 'Gem', gemId=gem, skillId=gem, variantId=gem,
                      nameSpec=case['skill'], level='20', enabled='true', quality='0')
    config = root.find('Config/ConfigSet')
    for key, value in case.get('conditions', {}).items():
        for old in config.findall(f"Input[@name='{key}']"):
            config.remove(old)
        kind = 'boolean' if isinstance(value, bool) else 'number'
        ET.SubElement(config, 'Input', name=key, **{kind: str(value).lower()})
    return ET.tostring(root, encoding='unicode')


def check(report, case, fixture):
    name = case['build']
    if report['client'] != fixture['client'] or report['weaponSet'] != case.get('weaponSet', 1):
        raise ValueError(f'{name} · неверный клиент или набор оружия')
    for code in ('unsupported', 'invalid'):
        paths = sorted(i['path'] for i in report['issues'] if i['code'] == code)
        if paths != sorted(case.get(code, [])):
            raise ValueError(f'{name} · {code} · {paths}')
    for key, expected in case['expected'].items():
        value = report['stats'].get(key)
        if value is None or not math.isclose(value, expected, abs_tol=fixture['tolerance'], rel_tol=0):
            raise ValueError(f'{name} · {key} · ожидалось {expected}, получено {value}')


def check_switch(client, xml):
    def call(name, **args):
        tool = dict(name='pob_' + name, arguments=args)
        return client.call('tools/call', tool)['structuredContent']

    call('import_xml', xml=xml)
    for index in (1, 2, 3):
        call('tree_options', mode=index)
        call('select_weapon_set', index=index)
        report = call('check_build')['result']['report']
        if report['weaponSet'] != index:
            raise ValueError(f'Не изменился набор оружия на {index}')
    call('tree_action', id=50042, action='refund')
    report = call('check_build')['result']['report']
    if report['weaponSet'] != 1 or len(report['pointCounts']) != 4:
        raise ValueError('После снятия узла 50042 остался активным третий набор')


def run(engine, folder):
    fixture = json.loads(FIXTURE.read_text(encoding='utf-8'))
    client = Client(engine)
    try:
        for case in fixture['cases']:
            xml = variant(folder, case, fixture['tree'])
            check(client.check(xml, {}), case, fixture)
            if case.get('masteries'):
                check_switch(client, xml)
    finally:
        client.p.stdin.close()
        client.p.wait(10)
    print(f"Проверено сценариев восхождения через MCP — {len(fixture['cases'])}.")


if __name__ == '__main__':
    run(sys.argv[1], Path(sys.argv[2]))
