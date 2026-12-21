"""Детерминированные испытания дерева и экипировки на данных клиента GGG."""
import argparse
import gzip
import json
import random
import xml.etree.ElementTree as ET
from pathlib import Path

# Умения в каждой строке используют одинаковый тип оружия.
STYLES = [
    ('Bone Wand', 'Attuned Wand', 'Arc', 'Orb of Storms'),
    ('Gelid Staff', 'Ashen Staff', 'Ice Nova', 'Frost Bomb'),
    ('Ashen Staff', 'Voltaic Staff', 'Fireball', 'Flame Wall'),
    ('Withered Wand', 'Bone Wand', 'Essence Drain', 'Frostbolt'),
    ('Gelid Staff', 'Voltaic Staff', 'Frostbolt', 'Comet'),
    ('Crude Bow', 'Warden Bow', 'Lightning Arrow', 'Lightning Rod'),
    ('Wooden Club', 'Spiked Club', 'Earthshatter', 'Rolling Slam'),
    ('Wrapped Quarterstaff', 'Long Quarterstaff', 'Ice Strike', 'Falling Thunder'),
    ('Makeshift Crossbow', 'Tense Crossbow', 'Explosive Shot', 'Glacial Bolt'),
    ('Voltaic Staff', 'Gelid Staff', 'Ball Lightning', 'Spark'),
]
SLOTS = {
    'Helmet': ('Rusted Greathelm', 'Soldier Greathelm'),
    'Gloves': ('Stocky Mitts', 'Riveted Mitts'),
    'Body Armour': ('Rusted Cuirass', 'Iron Cuirass'),
    'Boots': ('Rough Greaves', 'Iron Greaves'),
    'Belt': ('Rawhide Belt', 'Linen Belt'),
    'Ring 1': ('Ruby Ring', 'Sapphire Ring'),
    'Ring 2': ('Topaz Ring', 'Amethyst Ring'),
    'Amulet': ('Amber Amulet', 'Lapis Amulet'),
}


def route(nodes, start, count, rng, branch=None):
    path = [start]
    frontier = set()
    for _ in range(count):
        frontier.update(nodes[str(path[-1])]['edges'])
        frontier.difference_update(path)
        choices = [k for k in sorted(frontier) if eligible(nodes[str(k)], branch)]
        if not choices:
            raise ValueError(f'Нет продолжения пути от {start}')
        path.append(rng.choice(choices))
    return path


def eligible(node, branch):
    # Бесплатное объединение духов выдаёт движок после выбора предшественников.
    if node.get('free') and node.get('requires'):
        return False
    return (node.get('branch') == branch and not node.get('locked')
            and not node.get('parent')
            and node['kind'] in ('Normal', 'Notable', 'AscendNormal', 'AscendNotable'))


def add_tree(root, tree, hero, index, branch, level, rng):
    nodes = tree['nodes']
    path = route(nodes, hero['start'], level - 5, rng)
    path += route(nodes, branch['start'], 4, rng, branch['id'])
    # Пустые позиции отряда до выбора умения не дают пассивных свойств.
    # Убираем их после розыгрыша, сохраняя исходную последовательность генератора.
    path = [k for k in path if not nodes[str(k)]['id'].startswith('AscendancyDuelist1BlankNotable')]
    spec = ET.SubElement(ET.SubElement(root, 'Tree', activeSpec='1'), 'Spec',
                         classId=str(hero['id']), classInternalId=str(hero['id']),
                         ascendClassId=str(index), treeVersion=tree['version'],
                         nodes=','.join(map(str, path)))
    attrs = {name: [] for name in ('strNodes', 'intNodes', 'dexNodes')}
    for k in path:
        if 'choice' in nodes[str(k)]['stats']:
            attrs[rng.choice(list(attrs))].append(str(k))
    overrides = ET.SubElement(spec, 'Overrides')
    ET.SubElement(overrides, 'AttributeOverride', **{k: ','.join(v) for k,v in attrs.items()})


def add_items(root, bases, style, swap, rng):
    items = ET.SubElement(root, 'Items', activeItemSet='1')
    group = ET.SubElement(items, 'ItemSet', id='1', useSecondWeaponSet=str(swap).lower())
    slots = {key: rng.choice(names) for key, names in SLOTS.items()}
    slots.update({'Weapon 1': style[0], 'Weapon 1 Swap': style[1]})
    for i, (slot, base) in enumerate(slots.items(), 1):
        if (base,slot.removesuffix(' Swap')) not in bases:
            raise ValueError(base)
        ET.SubElement(group, 'Slot', itemId=str(i), name=slot)
        prop = rng.choice(['maximum Life', 'maximum Mana', 'Strength', 'Dexterity', 'Intelligence'])
        mod = f'+{rng.randint(5, 19)} to {prop}'
        ET.SubElement(items, 'Item', id=str(i)).text = f'Rarity: MAGIC\n{base}\n{mod}'


def add_skills(root, gems, style, level, n):
    skills = ET.SubElement(ET.SubElement(root, 'Skills', activeSkillSet='1'), 'SkillSet', id='1')
    for pos, name in enumerate(style[2:]):
        skill = ET.SubElement(skills, 'Skill', enabled='true', includeInFullDPS='true', mainActiveSkill='1')
        names = [name]
        if n >= len(STYLES) and not pos:
            names.append('Rapid Attacks II' if style[2] in ('Lightning Arrow','Earthshatter','Ice Strike','Explosive Shot') else 'Rapid Casting II')
        for gem in names:
            key = gems[gem]
            rank = '1' if gem != name else str(min(level // 5, 18))
            ET.SubElement(skill, 'Gem', gemId=key, nameSpec=gem, level=rank, enabled='true',
                          quality=str(5*(n%5)), skillId=key, statSetIndex='1', variantId=key)


def tree_data():
    with gzip.open(Path(__file__).parents[2]/'internal/domain/native/tree.json.gz') as stream:
        return json.load(stream)


# Контрольные XML и сверка с PoB используют одну выборку при смене данных клиента.
REFERENCE_SEED = 27353744


def add_sample_seed(parser):
    parser.add_argument('--sample-seed', type=int, default=REFERENCE_SEED,
                        help='Начальное число для выборки. По умолчанию сохранён контрольный набор XML.')


def generate(client, folder, tree, exposure=None, seed=0, sample_seed=REFERENCE_SEED):
    rng = random.Random(sample_seed if seed == 0 else f"{sample_seed}-{seed}")
    gems = {g['name']: g['id'] for g in client['gems']}
    bases = {(b['name'], slot) for b in client['items'] for slot in b['slots']}
    for name, hero in tree['classes'].items():
        for index, branch in enumerate(hero['branches'], 1):
            if not branch.get('name'):
                continue
            for n in range(2*len(STYLES)):
                style = STYLES[n%len(STYLES)]
                level = 70 + n
                root = ET.Element('PathOfBuilding2')
                ET.SubElement(root, 'Build', className=name, ascendClassName=branch['name'],
                              level=str(level), mainSocketGroup='1')
                add_tree(root, tree, hero, index, branch, level, rng)
                add_items(root, bases, style, n%2==1, rng)
                add_skills(root, gems, style, level, n)
                config = ET.SubElement(ET.SubElement(root, 'Config', activeConfigSet='1'), 'ConfigSet', id='1')
                ET.SubElement(config, 'Input', name='areaLevel', number='82')
                ET.SubElement(config, 'Input', name='ascendancyTrials', number='2')
                if exposure is not None:
                    ET.SubElement(config, 'Input', name='presenceExposureBase', number=str(exposure))
                ET.ElementTree(root).write(folder/f'{name}-{index}-{n:02}.xml',encoding='utf-8')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('client',type=Path)
    parser.add_argument('folder',type=Path)
    parser.add_argument('--presence-exposure-base', type=int, help='Явно указать базу восприимчивости в присутствии, %%')
    add_sample_seed(parser)
    args = parser.parse_args()
    if args.presence_exposure_base is not None and not 0 <= args.presence_exposure_base <= 100:
        parser.error('Нужна величина восприимчивости от 0 до 100')
    args.folder.mkdir(exist_ok=False)
    generate(json.loads(args.client.read_text()),args.folder,tree_data(),args.presence_exposure_base,
             sample_seed=args.sample_seed)
