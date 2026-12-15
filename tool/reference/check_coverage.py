"""Сверка отчётов CLI, MCP и полного расчёта на одном наборе XML без сети."""

import argparse
from collections import Counter
import json
from pathlib import Path
import subprocess
import tempfile

from audit import Client


def cli(engine, *args):
    return json.loads(subprocess.check_output([engine, 'coverage', *args]))


def call(client, name, **args):
    result = client.call('tools/call', dict(name='pob_' + name, arguments=args))
    return result['structuredContent']


def check_document(client, path):
    xml = path.read_text(encoding='utf-8')
    report = call(client, 'coverage_build', xml=xml)
    audit = client.check(xml, {})
    if report['input'] != audit['input'] or report['version']['rules'] != audit['package']:
        raise ValueError(f'Отчёт собран для других данных {path.name}')
    actual = {(row['code'], row['path'], row['message']) for row in audit.get('issues', [])}
    received = [(row['code'], row['path'], row['message']) for row in report['issues']]
    if received != sorted(actual) or report['byCode'] != Counter(code for code, _, _ in actual):
        raise ValueError(f'Потеря или повтор сообщений {path.name}')
    if not report['stats'] or any(audit['stats'].get(k) != v for k, v in report['stats'].items()):
        raise ValueError(f'Расходятся показатели {path.name}')
    return report


def check_diff(engine, client, first, last):
    with tempfile.TemporaryDirectory() as directory:
        before, after = (Path(directory) / name for name in ('before.json', 'after.json'))
        before.write_text(json.dumps(first), encoding='utf-8')
        after.write_text(json.dumps(last), encoding='utf-8')
        diff = cli(engine, 'diff', '--from', before, '--to', after)
    if diff != call(client, 'coverage_diff', **{'from': first, 'to': last}):
        raise ValueError('CLI и MCP по-разному сравнили отчёты')
    if diff['versionChanged'] or diff['inputChanged'] != (first['input'] != last['input']):
        raise ValueError('Не определена смена входа или данных')


def verify(engine, client, files):
    if cli(engine) != call(client, 'league_coverage'):
        raise ValueError('Разные сводки каталога в CLI и MCP')
    for kind in ('missing', 'bonus', 'pending', 'scenario', 'conditional'):
        page = cli(engine, 'list', '--kind', kind, '--limit', '10')
        if page != call(client, 'coverage_list', kind=kind, limit=10):
            raise ValueError(f'Разные страницы дерева в CLI и MCP для {kind}')
    first = None
    for i, path in enumerate(files):
        report = check_document(client, path)
        if i % 30 == 0 and cli(engine, 'build', '--file', path) != report:
            raise ValueError(f'Разные отчёты сборки {path.name}')
        if first is None:
            first = report
    check_diff(engine, client, first, first)
    check_diff(engine, client, first, report)
    print(f'Проверено отчётов MCP — {len(files)}. Команды coverage, list, build и diff согласованы с CLI.')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('engine', type=Path)
    parser.add_argument('folder', type=Path)
    args = parser.parse_args()
    files = sorted(args.folder.glob('*.xml'))
    if len(files) < 2:
        parser.error('Для сравнения нужны хотя бы два XML')
    engine = args.engine.resolve()
    client = Client(engine)
    try:
        verify(engine, client, files)
    finally:
        client.p.stdin.close()
        client.p.wait(10)


if __name__ == '__main__':
    main()
