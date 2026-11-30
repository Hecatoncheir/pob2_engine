"""Отчёт об изменениях данных и Lua между двумя закреплёнными ревизиями PoB."""

import argparse
import json
from pathlib import Path
import re
import subprocess


ROOT = Path(__file__).resolve().parents[1]
LOCK = ROOT / 'testdata/reference/sources.lock.json'
CACHE = ROOT / '.reference/pob-source-comparison.git'
UPSTREAM = 'https://github.com/PathOfBuildingCommunity/PathOfBuilding-PoE2.git'
PATHS = {
    'data': ('src/Data/', 'src/TreeData/', 'src/GameVersions.lua'),
    'lua': ('src/Classes/', 'src/Modules/', 'src/Launch.lua', 'src/LaunchServer.lua', 'src/lua/'),
}


def commit(value):
    if not re.fullmatch(r'[0-9a-f]{40}', value):
        raise argparse.ArgumentTypeError('укажите полный SHA коммита PoB')
    return value


def git(*args, check=True):
    return subprocess.run(
        ['git', '--git-dir', str(CACHE), *args],
        check=check, stdout=subprocess.PIPE, stderr=None if check else subprocess.DEVNULL,
    )


def prepare(revisions):
    if not (CACHE / 'HEAD').is_file():
        CACHE.parent.mkdir(parents=True, exist_ok=True)
        git('init', '--bare', '--quiet')
    missing = [
        revision for revision in dict.fromkeys(revisions)
        if git('cat-file', '-t', revision, check=False).stdout != b'commit\n'
    ]
    if missing:
        git('fetch', '--quiet', '--no-tags', '--depth=1', '--filter=blob:none', UPSTREAM, *missing)
    for revision in revisions:
        git('cat-file', '-e', revision + '^{commit}')


def changes(previous, candidate, paths):
    output = git('diff', '--no-renames', '--name-status', '-z', previous, candidate, '--', *paths).stdout
    fields = output.decode('utf-8').split('\0')[:-1]
    return [
        {'status': status, 'path': path}
        for status, path in zip(fields[::2], fields[1::2], strict=True)
    ]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('candidate', type=commit, help='полный SHA кандидата PoB')
    parser.add_argument('--previous', type=commit, default=json.loads(LOCK.read_text('utf-8'))['pob']['commit'],
                        help='полный SHA базы, по умолчанию из манифеста эталонов')
    args = parser.parse_args()
    prepare((args.previous, args.candidate))
    report = {'previous': args.previous, 'candidate': args.candidate}
    report.update({group: changes(args.previous, args.candidate, paths) for group, paths in PATHS.items()})
    print(json.dumps(report, ensure_ascii=False, indent=2))


if __name__ == '__main__':
    main()
