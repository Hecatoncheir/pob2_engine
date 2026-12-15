"""Сверка отчётов MCP с предыдущим выпуском на неизменных примерах GGG."""
import csv
import json
import math
import sys
from pathlib import Path

FIELDS = 'Life Mana Spirit EnergyShield Armour Evasion FullDPS EffectiveHitPool FireResist ColdResist LightningResist ChaosResist SkillPartDPS'.split()
BASE = Path(__file__).with_name('regression.csv')


def reports(directory):
    seen = set()
    for path in sorted(directory.glob('*.json')):
        data = json.loads(path.read_text(encoding='utf-8'))
        if data['input'] in seen:
            raise ValueError(f'Повтор сборки {path.name}')
        seen.add(data['input'])
        for issue in data['issues']:
            if issue['code'] == 'unsupported':
                raise ValueError(f"{path.stem} · {issue['path']} · {issue['message']}")
        stats = data['stats']
        yield [path.stem, data['input'], *[stats.get(key) for key in FIELDS]]
    if len(seen) != 540:
        raise ValueError(f'Получено {len(seen)} примеров из 540')


def check(folder, baseline=BASE):
    with baseline.open(encoding='utf-8', newline='') as stream:
        rows = csv.reader(stream)
        if next(rows) != ['case', 'input', *FIELDS]:
            raise ValueError('Неверные заголовки таблицы проверки')
        for ref, actual in zip(rows, reports(folder), strict=True):
            if actual[:2] != ref[:2]:
                raise ValueError(f'Изменился исходный XML {actual[0]}')
            for key, old, new in zip(FIELDS, ref[2:], actual[2:], strict=True):
                if old == '' and new is None:
                    continue
                if old == '' or new is None or not math.isclose(float(old), new, abs_tol=1e-6, rel_tol=1e-8):
                    raise ValueError(f'{actual[0]} · {key} · было {old}, стало {new}')


if __name__ == '__main__':
    check(Path(sys.argv[1]))
    print('Проверено 540 XML и 13 показателей, включая отсутствие значения.')
