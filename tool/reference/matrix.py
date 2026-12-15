"""Расширенная офлайн-проверка через независимые процессы MCP с одинаковыми XML для двух версий."""
import argparse
from collections import Counter
from concurrent.futures import ThreadPoolExecutor
import hashlib
import json
import math
import re
from pathlib import Path
import tempfile
import xml.etree.ElementTree as ET

from audit import Client
from regression import FIELDS
from scenarios import REFERENCE_SEED, add_sample_seed, generate, tree_data

MODES = ('first', 'clear', 'boss', 'peak', 'custom')


def vary(xml, index):
    root = ET.fromstring(xml)
    slot = root.find('Items/ItemSet')
    spec = root.find('Tree/Spec')
    if '50042' in spec.get('nodes').split(','):
        slot.set('useSecondWeaponSet', 'false')
        slot.set('useThirdWeaponSet', 'true')
        slot.find("Slot[@name='Weapon 1 Swap']").set('name', 'Weapon 1 Third')
    config = root.find('Config/ConfigSet')
    ET.SubElement(config, 'Input', name='battleScenario', string=MODES[index % len(MODES)])
    ET.SubElement(config, 'Input', name='rotationSeconds', number=str(3 + index % 12))
    ET.SubElement(config, 'Input', name='independentCooldowns', boolean=str(index % 2 == 0).lower())
    return ET.tostring(root, encoding='unicode')


def corpus(client, tree, count=5000, sample_seed=REFERENCE_SEED):
    seen = set()
    for batch in range(math.ceil(count / 540)):
        with tempfile.TemporaryDirectory() as tmp:
            folder = Path(tmp)
            generate(client, folder, tree, seed=batch, sample_seed=sample_seed)
            for i, path in enumerate(sorted(folder.glob('*.xml'))):
                xml = path.read_text(encoding='utf-8')
                if batch:
                    xml = vary(xml, i + batch)
                digest = hashlib.sha256(xml.encode()).hexdigest()
                if digest in seen:
                    raise ValueError(f'Повтор документа {path}')
                seen.add(digest)
                yield f'{batch}-{path.stem}', xml
                if len(seen) == count:
                    return
    raise ValueError('Недостаточно уникальных сборок')


def property_id(issue):
    match = re.match(r'Позиция (\d+) ', issue['message'])
    if match:
        return 'tree.' + match[1]
    return issue['path'] + ' — ' + issue['message']


def property_variant(issue):
    # Одна позиция может иметь разные эффекты в зависимости от восхождения.
    match = re.match(r'Позиция (\d+) \((.+)\) — не учтено свойств', issue['message'])
    if match:
        return f'tree.{match[1]} · {match[2]}'
    return property_id(issue)


def metrics(report):
    stats = report['stats']
    if any(not math.isfinite(v) for v in stats.values()):
        raise ValueError('Получено неконечное число')
    return dict(input=report['input'], weapon=report['weaponSet'],
                stats={key: stats.get(key) for key in FIELDS},
                variants=sorted({property_variant(i) for i in report['issues'] if i['code']=='unsupported'}),
                unsupported=sorted({property_id(i) for i in report['issues'] if i['code']=='unsupported'}),
                issues=sorted((i['code'],i['path']) for i in report['issues']))


def process(exe, cases):
    client = Client(exe)
    try:
        return {name: metrics(client.check(xml, {})) for name, xml in cases}
    finally:
        client.p.stdin.close()
        client.p.wait(10)


def compare(old, new):
    if old.keys() != new.keys():
        raise ValueError('Изменился состав выборки')
    for key in sorted(old):
        a,b = old[key],new[key]
        if a['input'] != b['input']:
            raise ValueError('Изменён входной XML ' + key)
        for field in FIELDS:
            left,right = a['stats'][field],b['stats'][field]
            if left != right and (None in (left,right) or not math.isclose(left,right,rel_tol=1e-8,abs_tol=1e-6)):
                yield [key,field,left,right]
        if a['weapon'] != b['weapon']:
            yield [key,'weapon',a['weapon'],b['weapon']]
        if 'unsupported' in a and a['unsupported'] != b['unsupported']:
            yield [key,'unsupported',a['unsupported'],b['unsupported']]
        if list(map(tuple,a['issues'])) != list(map(tuple,b['issues'])):
            yield [key,'issues',a['issues'],b['issues']]


def coverage(rows):
    issues = Counter(code for r in rows.values() for code,_ in r['issues'])
    sets = Counter(r['weapon'] for r in rows.values())
    invalid = [name for name,r in rows.items() if any(code=='invalid' for code,_ in r['issues'])]
    positive = sum((r['stats']['FullDPS'] or 0)>0 for r in rows.values())
    missing = Counter(k for r in rows.values() for k in r['unsupported'])
    examples = {k:next(name for name in sorted(rows) if k in rows[name]['unsupported']) for k in missing}
    variants = Counter(k for r in rows.values() for k in r.get("variants", r["unsupported"]))
    affected = sum(bool(r['unsupported']) for r in rows.values())
    return dict(count=len(rows), positive=positive, weaponSets=sets, issues=issues,
                unsupported=missing, variants=variants, affected=affected, examples=examples, invalid=sorted(invalid))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('engine')
    parser.add_argument('client',type=Path)
    parser.add_argument('output',type=Path)
    parser.add_argument('--count', type=int, choices=(5000, 10000), default=5000, help='Число уникальных сборок')
    parser.add_argument('--previous',type=Path)
    parser.add_argument('--workers',type=int,choices=range(1,17),default=4)
    add_sample_seed(parser)
    args = parser.parse_args()
    args.output.mkdir(exist_ok=False)
    cases = list(corpus(json.loads(args.client.read_text(encoding='utf-8')),tree_data(), args.count, args.sample_seed))
    parts = [cases[i::args.workers] for i in range(args.workers)]
    with ThreadPoolExecutor(args.workers) as pool:
        batches = pool.map(lambda part:process(args.engine,part),parts)
        rows = {k:v for batch in batches for k,v in batch.items()}
    summary = coverage(rows)
    def write(name,data):
        (args.output/name).write_text(json.dumps(data,ensure_ascii=False,sort_keys=True),encoding='utf-8')
    write('metrics.json',rows)
    write('coverage.json',summary)
    print(summary['count'],summary['positive'],summary['weaponSets'],summary['issues'])
    if len(set(r['input'] for r in rows.values())) != args.count or set(summary['weaponSets']) != {1,2,3}:
        raise ValueError('Повторы входов или пропущен набор оружия')
    if args.previous:
        previous=json.loads((args.previous/'metrics.json').read_text(encoding='utf-8'))
        changes=list(compare(previous,rows))
        write('changes.json',changes)
        print('Изменений',len(changes))
        if changes:
            raise SystemExit(1)


if __name__ == '__main__':
    main()
