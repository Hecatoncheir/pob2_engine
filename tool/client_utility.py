"""Шкалы вспомогательных умений из проверенного снимка клиента 27491293."""
import argparse
import json
from pathlib import Path

from client_catalog import Table
from client_combat import pairs
from client_resources import read

FIELDS = {
    'LifeRemnantsPlayer': 'life_remnants_gain_per_globe',
    'GhostDancePlayer': 'base_cooldown_modifiable_repeat_interval_ms',
    'WindDancerPlayer': 'wind_dancer_stages_gained_every_x_ms',
    'CreateShadeScapegoatPlayer': 'skill_shade_base_maximum_life',
}


def extract(folder):
    groups = Table(read(folder, 'grantedeffectstatsets.datc64'), 125)
    levels = Table(read(folder, 'grantedeffectstatsetsperlevel.datc64'), 180)
    stats = Table(read(folder, 'stats.datc64'), 106)
    names = {i: groups.text(i) for i in range(groups.count)}
    values = {key: {} for key in FIELDS}
    for i in range(levels.count):
        name = names.get(levels.get(i, 0))
        if name not in FIELDS:
            continue
        level = levels.get(i, 16)
        value = pairs(stats, levels, i, 124, 44)[FIELDS[name]]
        if level in values[name] or value <= 0:
            raise ValueError(f'Некорректная шкала {name} на уровне {level}')
        values[name][level] = value
    for name, rows in values.items():
        if not set(range(1, 41)).issubset(rows):
            raise ValueError(f'Неполная шкала {name}')
    return {'build': '27491293', 'values': values}


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('folder', type=Path)
    parser.add_argument('out', type=Path)
    args = parser.parse_args()
    args.out.write_text(json.dumps(extract(args.folder), sort_keys=True, indent=2)+'\n')
