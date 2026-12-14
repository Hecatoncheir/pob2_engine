"""Разбор строк дерева GGG в изолированном PoB. Подготовка правил для ревью."""
import argparse
import collections
import gzip
import hashlib
import json
from pathlib import Path
import re
import subprocess

HERE = Path(__file__).resolve().parent
DOMAIN = HERE.parents[1] / 'internal/domain'
NUMBER = re.compile(r'\d+(?:\.\d+)?')
# Разрешаем только проверенное сочетание шаблона, области действия и тегов PoB.
# Положительный и отрицательный эффекты задаются разными строками.
SIMPLE = {
    'increased area of effect of curses': ('AreaOfEffect|INC|-|Curse|-', 'CurseArea'),
    'increased parried debuff duration': ('ParryDebuffDuration|INC|-|-|-', 'ParryDuration'),
    'increased parried debuff magnitude': ('ParryDebuffMagnitude|INC|-|-|-', 'ParryMagnitude'),
    'increased bolt speed': ('ProjectileSpeed|INC|Crossbow|-|-', 'BoltSpeed'),
    'increased immobilisation buildup': ('EnemyImmobilisationBuildup|INC|-|-|-', 'ImmobilisationBuildup'),
    'increased warcry duration': ('Duration|INC|-|Warcry|-', 'WarcryDuration'),
    'increased projectile stun buildup': ('EnemyHeavyStunBuildup|INC|Projectile|-|-', 'ProjectileStunBuildup'),
    'reduced effect of curses on you': ('CurseEffectOnSelf|INC|-|-|-', 'CurseEffectOnSelf'),
    'increased cost efficiency of attacks': ('CostEfficiency|INC|-|-|type=SkillType/skillType=1', 'AttackCostEfficiency'),
}
# шаблон, название и область в PoB, условие PoB, показатель и условие движка
CONDITIONAL = [
    ("increased damage if you've killed recently", 'Damage|INC|-', 'KilledRecently', 'Damage', 'killedRecently'),
    ("increased movement speed if you've pinned an enemy recently", 'MovementSpeed|INC|-', 'PinnedEnemyRecently', 'MovementSpeed', 'pinnedRecently'),
    ('increased attack speed while dual wielding', 'Speed|INC|Attack', 'DualWielding', 'Speed.attack', 'dualWielding'),
    ('increased attack damage while dual wielding', 'Damage|INC|Attack', 'DualWielding', 'Damage.attack', 'dualWielding'),
    ("increased projectile damage if you've dealt a melee hit in the past eight seconds", 'Damage|INC|Projectile', 'HitMeleeRecently', 'Damage.projectile', 'meleeHitLastEight'),
    ("increased melee damage if you've dealt a projectile attack hit in the past eight seconds", 'Damage|INC|Melee', 'HitProjectileRecently', 'Damage.melee', 'projectileHitLastEight'),
    ('increased stun threshold while on full life', 'StunThreshold|INC|-', 'FullLife', 'StunThreshold', '!notFullLife'),
    ('increased attack damage while on full life', 'Damage|INC|Attack', 'FullLife', 'Damage.attack', '!notFullLife'),
    ('increased attack damage while on low life', 'Damage|INC|Attack', 'LowLife', 'Damage.attack', 'lowLife'),
    ('increased life regeneration rate while on low life', 'LifeRegen|INC|-', 'LowLife', 'LifeRegenRate', 'lowLife'),
    ("increased stun threshold if you haven't been stunned recently", 'StunThreshold|INC|-', 'neg=true/var=StunnedRecently', 'StunThreshold', '!stunnedRecently'),
    ("faster start of energy shield recharge if you've been stunned recently", 'EnergyShieldRechargeFaster|INC|-', 'StunnedRecently', 'EnergyShieldRechargeStart', 'stunnedRecently'),
]


def verified():
    rules = {'#% '+key: (*value, '') for key, value in SIMPLE.items()}
    for key, scope, tag, stat, condition in CONDITIONAL:
        suffix = tag if tag.startswith('neg=') else 'var='+tag
        rules['#% '+key] = (scope+'|-|type=Condition/'+suffix, stat, condition)
    rules['spell skills have #% increased area of effect'] = (
        'AreaOfEffect|INC|-|-|type=SkillType/skillType=2', 'SpellArea', '')
    rules['#% increased melee damage against heavy stunned enemies'] = (
        'Damage|INC|Melee|-|type=ActorCondition/actor=enemy/var=HeavyStunned', 'Damage.melee', 'enemyHeavyStunned')
    return rules


def tree_lines(tree):
    tables = [tree['nodes']]
    for cls in tree['classes'].values():
        tables.extend(v.get('overrides', {}) for v in [cls, *cls['branches']])
    index = collections.defaultdict(set)
    for table in tables:
        for pos, node in table.items():
            for line in node.get('lines', []):
                if line.strip():
                    index[line].add(int(pos))
    return {key: sorted(ids) for key, ids in sorted(index.items())}


def probe(args, index):
    lines = [s for s in index if not re.search(r'[\x00-\x1f]', s)]
    sample = args.out / 'sample'
    sample.mkdir(exist_ok=True)
    (sample/'lines').write_text(''.join(s+'\n' for s in lines))
    cmd = ['bash', HERE/'run.sh', args.src, sample, args.runtime, args.native, 'probe']
    result = subprocess.run(cmd, check=True, text=True, stdout=subprocess.PIPE)
    parsed = {}
    for row in result.stdout.split('\n'):
        if not row.startswith('RULE\t'):
            continue
        _, line, status, extra, *fields = row.split('\t')
        if line in parsed or len(fields) % 10:
            raise ValueError(f'Некорректный ответ для {line}')
        parsed[line] = dict(status=status, extra=extra, mods=[fields[i:i+10] for i in range(0,len(fields),10)])
    if set(lines) != parsed.keys():
        raise ValueError('Неполный ответ PoB')
    return {s: dict(nodes=ids, **parsed.get(s, {'status':'multiline'})) for s, ids in index.items()}


def candidate(line, parsed, accepted):
    if parsed['status'] != 'parsed' or parsed['extra'] or len(parsed['mods']) != 1:
        return None
    key = NUMBER.sub('#', line.lower())
    if key not in accepted:
        return None
    signature, stat, condition = accepted[key]
    mod = parsed['mods'][0]
    value = NUMBER.search(line).group()
    negative = 'reduced' in key
    expected = ('-' if negative else '') + value
    if mod[2] != expected or mod[-1] != expected + ' = ' + signature:
        return None
    tail = ', formula: opposite' if negative else ''
    if condition:
        tail += ', condition: ' + json.dumps(condition)
    return '  - {group: property, key: '+json.dumps(key)+', stat: "'+stat+'", kind: INC'+tail+'}'


def proposals(entries):
    accepted = verified()
    groups = collections.defaultdict(set)
    for line, parsed in entries.items():
        key = NUMBER.sub('#', line.lower())
        if key in accepted:
            groups[key].add(candidate(line, parsed, accepted))
    # Различия хотя бы для одного значения блокируют весь шаблон.
    return sorted(next(iter(g)) for g in groups.values() if len(g) == 1 and None not in g)


def changes(before, after):
    return {key: sorted(k for k in before[key].keys() | after[key].keys()
                        if before[key].get(k) != after[key].get(k)) for key in ('lua','lines')}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ('src','runtime','native','out'):
        parser.add_argument(name, type=Path)
    parser.add_argument('--tree', type=Path, default=DOMAIN/'native/tree.json.gz')
    parser.add_argument('--previous', type=Path)
    parser.add_argument('--check', action='store_true', help='Проверить утверждённые правила и изменения снимка')
    args = parser.parse_args()
    args.out.mkdir(parents=True, exist_ok=True)
    with gzip.open(args.tree) as file:
        entries = probe(args, tree_lines(json.load(file)))
    lua = {str(f.relative_to(args.src)): hashlib.sha256(f.read_bytes()).hexdigest()
           for f in sorted(args.src.rglob('*.lua')) if f.is_file()}
    snapshot = dict(lua=lua, lines=entries)
    previous = json.loads(args.previous.read_text()) if args.previous else snapshot
    diff = changes(previous, snapshot)
    for name, result in [('snapshot',snapshot),('changes',diff)]:
        (args.out/(name+'.json')).write_text(json.dumps(result, ensure_ascii=False, indent=2)+'\n')
    yaml = ''.join(v+'\n' for v in proposals(entries))
    (args.out/'bindings.yaml').write_text(yaml)
    print(dict(collections.Counter(v['status'] for v in entries.values())), len(proposals(entries)), 'правил')
    if args.check:
        block = (DOMAIN/'rules/rules.yaml').read_text().split('# BEGIN reference\n')[-1].split('# END reference')[0]
        if not yaml or block != yaml or any(diff.values()):
            raise SystemExit('Изменились правила, исходный код Lua или строки дерева. Проверьте снимок.')


if __name__ == '__main__':
    main()
