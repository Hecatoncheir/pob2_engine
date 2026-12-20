"""Ограничения поддержек для действий приспешников из снимка 27491293."""
import argparse
import json
from pathlib import Path

from client_catalog import ROOT, Table
from client_resources import gem_links, read

OUTPUT = ROOT.parent / "internal/domain/clientmeta/minion_supports.json"


def ignored_types(snapshot):
    def table(name, size):
        return Table(read(snapshot, name + ".datc64"), size)

    effects = table("grantedeffects", 298)
    rows = dict(gem_links(table, table("baseitemtypes", 365)))
    supports = json.loads(OUTPUT.with_name("client.json").read_bytes())["supports"]
    result = []
    for key in sorted(supports):
        # GrantedEffects, байт 96. Для самой группы по-прежнему
        # проверяются её собственные типы, включая CreatesMinion.
        flag = effects.get(rows[key], 96, "B")
        if flag not in (0, 1):
            raise ValueError(f"Изменилась структура GrantedEffects для {key}")
        if flag:
            result.append(key)
    return result


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("snapshot", type=Path)
    result = ignored_types(parser.parse_args().snapshot)
    OUTPUT.write_text(json.dumps(result, indent=2) + "\n")
    print("Поддержек без наследования типов приспешника", len(result))
