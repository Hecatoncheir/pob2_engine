"""Проверка через MCP без открытия профиля. Эталонный журнал можно пропустить."""
import argparse
from passives import compare_trees
import collections
import csv
import hashlib
import json
import math
import subprocess
import xml.etree.ElementTree as ET
from pathlib import Path

MAIN = 'Life Mana EnergyShield Armour Evasion CritChance Speed AverageDamage'.split()
EXTRA = 'Str Dex Int Spirit FireResist ColdResist LightningResist ChaosResist SkillPartDPS'.split()


def read_reference(log):
    cases, extras = {}, {}
    if log is None:
        return cases, extras
    for line in log.read_text().splitlines():
        fields = line.split('\t')
        if fields[0] not in ('CASE', 'RESOURCES'):
            continue
        rows = cases if fields[0] == 'CASE' else extras
        idx = int(fields[1])
        if idx in rows:
            raise ValueError(f'Повтор строки {fields[0]} для примера {idx}')
        rows[idx] = fields[2:]
    return cases, extras


def reference(records, idx, xml):
    cases, extras = records
    if idx not in cases:
        return {}, 'нет эталона'
    hero, ascendancy, level, allocated, *values = cases[idx]
    doc = ET.fromstring(xml)
    info = doc.find('Build')
    if (hero, ascendancy, level) != tuple(info.get(k) for k in ('className','ascendClassName','level')):
        return {}, 'отличается класс, восхождение или уровень'
    nodes = set(filter(None,doc.find('Tree/Spec').get('nodes','').split(',')))
    if not nodes.issubset(allocated.split(',')):
        return {}, 'не все узлы импортированы'
    raw = dict(zip(MAIN, values[:len(MAIN)], strict=True))
    if idx in extras:
        raw.update(zip(EXTRA, extras[idx], strict=True))
    return {k:float(v) for k,v in raw.items() if v and math.isfinite(float(v))}, ''


def read_scopes(log):
    scopes = {}
    for line in log.read_text().splitlines():
        if not line.startswith("SCOPE\t"):
            continue
        _, idx, spirit, recent, frequency, level = line.split('\t')
        if int(idx) in scopes:
            raise ValueError(f'Повтор условий для строки {idx}')
        scopes[int(idx)] = (float(spirit), int(recent), float(frequency), int(level))
    return scopes


def direct_reference(expected, scope, xml):
    # Контракт сравнения выбираем только по внешнему журналу и XML.
    # Значения движка ещё не получены. Сохраняем число проверок и допуски.
    spirit, recent, frequency, level = scope
    doc = ET.fromstring(xml)
    inputs = {i.get("name"): i.get("number") for i in doc.findall("Config/ConfigSet/Input")}
    enemy = inputs.get("enemyLevel") or inputs.get("areaLevel")
    if enemy and float(enemy) != level:
        raise ValueError("Разные уровни цели в XML и в журнале")
    result = expected.copy()
    result["Spirit"] = spirit
    if recent:
        result["EvasionAfterHit"] = result.pop("Evasion")
    result["DamagePerAttempt"] = result.pop("AverageDamage")
    target = "SingleStreamDPS" if frequency > 0 else "DirectHitDPS"
    result[target] = result.pop("SkillPartDPS")
    return result


class Client:
    def __init__(self, path):
        self.p = subprocess.Popen([path, 'workbench'], stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)
        self.seq = 0
        self.call('initialize', dict(protocolVersion='2025-11-25', capabilities={}, clientInfo=dict(name='audit', version='1')))
        self.call('notifications/initialized', {}, True)

    def call(self, method, params, notify=False):
        self.seq += 1
        req = dict(jsonrpc='2.0', method=method, params=params)
        if not notify:
            req['id'] = self.seq
        print(json.dumps(req), file=self.p.stdin, flush=True)
        if notify:
            return
        for line in self.p.stdout:
            response = json.loads(line)
            if response.get('id') == self.seq:
                if 'error' in response or response['result'].get('isError'):
                    raise ValueError(str(response)[:500])
                return response['result']
        raise RuntimeError('MCP завершился до ответа')

    def check(self, xml, expected):
        params = dict(name='pob_audit', arguments=dict(xml=xml, expected=expected, absolute=0.00001, relative=0.001))
        return self.call('tools/call', params)['structuredContent']


def run(args, client):
    files = sorted(args.folder.glob('*.xml'))
    refs = read_reference(args.log)
    scopes = read_scopes(args.log) if args.direct else {}
    if args.direct and set(refs[1]) != set(refs[0]):
        raise ValueError("Для каждого документа нужна строка RESOURCES из check.lua")
    if args.direct and set(scopes) != set(range(len(files))):
        raise ValueError("Для каждого документа нужна строка SCOPE из check.lua")
    if not files or args.log and set(refs[0]) != set(range(len(files))):
        raise ValueError('Нужны все XML и ровно одна строка CASE на каждый пример')
    if args.log:
        hashes = json.loads((args.prepared / 'hashes.json').read_text())
        for path in files:
            if hashes[path.stem] != hashlib.sha256(path.read_bytes()).hexdigest():
                raise ValueError(f'Изменился исходный XML {path.name}')
    stats = collections.Counter()
    seen = set()
    with (args.out/'differences.csv').open('w', newline='') as stream:
        writer = csv.writer(stream)
        writer.writerow(['Пример','Показатель','Ожидалось','Получено','Разница','Причина'])
        for idx, path in enumerate(files):
            xml = path.read_text()
            expected, reason = reference(refs,idx,xml)
            if args.direct and not reason:
                if len(expected) != len(MAIN) + len(EXTRA):
                    raise ValueError(f"Неполный набор показателей PoB для {path.name}")
                expected = direct_reference(expected, scopes[idx], xml)
            report = client.check(xml,expected)
            seen.add(report['input'])
            stats[report['status']] += 1
            stats['matchedMetrics'] += report['matched']
            (args.out/(path.stem+'.json')).write_text(json.dumps(report,ensure_ascii=False,sort_keys=True))
            if reason:
                writer.writerow([path.stem,'','','','',reason])
            for key, d in report['differences'].items():
                if key == 'Spirit' and d['expected'] == 1 and d.get('actual') == 0:
                    d['reason'] = 'Минимум духа во внешнем расчёте равен 1'
                if key in ('Armour','EnergyShield','Evasion') and abs(d.get('delta', 1)) <= 0.5:
                    d['reason'] = 'Разница в пределах округления до целого'
                stats['differentMetrics'] += 1
                writer.writerow([path.stem,key,d['expected'],d.get('actual'),d.get('delta'),d['reason']])
    if args.passives:
        compare_trees(args, files)
    print(json.dumps(dict(stats,total=len(files),unique=len(seen))))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('engine')
    parser.add_argument('folder',type=Path)
    parser.add_argument('out',type=Path)
    parser.add_argument('--log',type=Path)
    parser.add_argument('--prepared',type=Path)
    parser.add_argument('--direct', action='store_true',
                        help='Сравнить прямые попадания при одинаковых условиях по журналу со строками SCOPE')
    parser.add_argument('--passives', action='store_true', help='Сравнить неподдержанные узлы дерева по ID')
    args = parser.parse_args()
    if args.passives and not args.log:
        parser.error('Для --passives нужен внешний журнал')
    if args.direct and not args.log:
        parser.error('Для --direct нужен внешний журнал')
    if args.log and not args.prepared:
        parser.error('Для сверки необходим каталог --prepared')
    args.out.mkdir(exist_ok=False)
    client = Client(args.engine)
    try:
        run(args,client)
    finally:
        client.p.stdin.close()
        client.p.wait(10)
