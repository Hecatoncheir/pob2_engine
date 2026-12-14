"""Сверка узлов по ID. Одно сообщение может включать несколько свойств."""
import collections
import csv
import json
import re
import xml.etree.ElementTree as ET

NODE = re.compile(r'Позиция (\d+) \((.+)\) — не учтено свойств: (\d+)')


def read_tree(log, count):
    ids, done = {}, set()
    marked = collections.defaultdict(set)
    for line in log.read_text().splitlines():
        if not line.startswith('POB\t'):
            continue
        _, kind, number, *fields = line.split('\t')
        i = int(number)
        if kind == 'tree' and fields[3] in ('unknown', 'extra'):
            marked[i].add(int(fields[0]))
        if kind == 'ids':
            if i in ids:
                raise ValueError(f'Повтор дерева {i}')
            ids[i] = {int(v) for v in fields[0].split(',') if v}
        if kind == 'done':
            done.add(i)
    if ids.keys() != set(range(count)) or ids.keys() != done or marked.keys() - done:
        raise ValueError('Нужен полный журнал check.lua с данными узлов')
    return ids, marked


def unsupported(issues):
    found = set()
    for issue in issues:
        if issue['path'] != 'tree' or issue['code'] != 'unsupported':
            continue
        match = NODE.fullmatch(issue['message'])
        if not match:
            raise ValueError('Неизвестный формат сообщения дерева')
        found.add(int(match[1]))
    return found


def remaining(folder, files):
    """Сгруппировать только отмеченные позиции, сохраняя различия классов."""
    cases = collections.defaultdict(list)
    for path in files:
        report = json.loads((folder/(path.stem+'.json')).read_text())
        for issue in report.get('issues', []):
            if issue['path'] == 'tree' and issue['code'] == 'unsupported':
                match = NODE.fullmatch(issue['message'])
                if not match:
                    raise ValueError('Неизвестный формат сообщения дерева')
                cases[match.groups()].append(path.stem)
    with (folder/'remaining.csv').open('w', encoding='utf-8', newline='') as stream:
        writer = csv.writer(stream, lineterminator='\n')
        writer.writerow(['Позиция', 'Название', 'Свойств вне расчёта', 'Сборок', 'Пример'])
        for key, names in sorted(cases.items(), key=lambda row: (-len(row[1]), int(row[0][0]))):
            writer.writerow([*key, len(names), names[0]])


def compare_trees(args, files):
    names = json.loads((args.prepared/'cases.json').read_text())
    if names != [path.stem for path in files]:
        raise ValueError('Нарушен порядок примеров')
    ids, marked = read_tree(args.log, len(files))
    hits = collections.defaultdict(collections.Counter)
    for i, path in enumerate(files):
        spec = ET.parse(path).find('Tree/Spec')
        selected = {int(v) for v in spec.get('nodes','').split(',') if v}
        report = json.loads((args.out/(path.stem+'.json')).read_text())
        go, lua = unsupported(report.get('issues', [])), marked[i]
        if selected - ids[i] or (go | lua) - selected:
            raise ValueError(f'Разный набор узлов у {path.name}')
        for node in go | lua:
            label = 'both' if node in go & lua else 'go' if node in go else 'lua'
            hits[node][label] += 1
    total = sum(hits.values(), collections.Counter())
    with (args.out/'passives.csv').open('w',newline='') as stream:
        writer = csv.writer(stream)
        writer.writerow(['ID','Только PoB II','Оба','Только PoB'])
        for node in sorted(hits,key=lambda n: (-hits[n]['go'], n)):
            writer.writerow([node,hits[node]['go'],hits[node]['both'],hits[node]['lua']])
    remaining(args.out, files)
    print(json.dumps(dict(total)))
