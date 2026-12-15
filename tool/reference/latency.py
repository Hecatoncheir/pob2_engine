"""Замер запуска локального MCP и повторного расчёта одних и тех же XML."""

import argparse
import hashlib
import json
import math
from pathlib import Path
from time import perf_counter_ns

from audit import Client


def describe(samples):
    ordered = sorted(samples)
    def percentile(p):
        return round(ordered[math.ceil(p * len(ordered)) - 1] / 1e6, 3)
    return dict(count=len(ordered), p50ms=percentile(.5), p95ms=percentile(.95),
                maximumMs=percentile(1))


def signature(report):
    # Не сохраняем исходные документы, названия файлов и тексты сборок.
    issues = sorted(json.dumps(row, sort_keys=True) for row in report.get('issues', []))
    values = json.dumps([report['stats'], issues, report.get('status')], sort_keys=True,
                        allow_nan=False).encode()
    return hashlib.sha256(values).digest()


def measure(engine, documents, rounds):
    if not documents or rounds < 2:
        raise ValueError('Нужны XML и как минимум два прохода')
    expected = {}
    cold, warm = [], []
    for _ in range(rounds):
        start = perf_counter_ns()
        client = Client(engine)
        try:
            for index, xml in enumerate(documents):
                if index:
                    start = perf_counter_ns()
                report = client.check(xml, {})
                (warm if index else cold).append(perf_counter_ns() - start)
                key = signature(report)
                if expected.setdefault(index, key) != key:
                    raise ValueError(f'Изменился результат повторной проверки XML № {index + 1}')
        finally:
            client.p.stdin.close()
            client.p.wait(15)
    return dict(documents=len(documents), rounds=rounds, startAndFirst=describe(cold),
                warm=describe(warm) if warm else None)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('engine', type=Path)
    parser.add_argument('cases', type=Path)
    parser.add_argument('--rounds', type=int, default=3)
    args = parser.parse_args()
    docs = [p.read_text(encoding='utf-8') for p in sorted(args.cases.glob('*.xml'))]
    print(json.dumps(measure(args.engine.resolve(), docs, args.rounds)))
