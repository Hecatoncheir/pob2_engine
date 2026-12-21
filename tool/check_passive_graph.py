"""Сверка клиентского графа версии 3 с экспортом GGG и обоими графами движка."""
import argparse
import gzip
import json
import struct
from pathlib import Path

NATIVE = Path(__file__).resolve().parents[1] / "internal/domain/native"


def read_graph(file):
    def read(fmt):
        fmt = "<" + fmt
        return struct.unpack(fmt, file.read(struct.calcsize(fmt)))

    version, orbits = read("HB")
    if version != 3:
        raise ValueError(f"Неизвестный формат графа {version}")
    read(f"{orbits}B")
    starts, = read("I")
    read(f"{starts}Q")
    count, = read("I")
    nodes, edges = {}, set()
    for _ in range(count):
        x, y, _, _, _, size = read("ffIIBI")
        for _ in range(size):
            key, orbit, index, links = read("4I")
            if str(key) in nodes:
                raise ValueError(f"Повтор позиции {key}")
            nodes[str(key)] = (x, y, orbit, index)
            for _ in range(links):
                target, _ = read("2I")
                edges.add((str(key), str(target)))
    if file.read(1):
        raise ValueError("Остались непрочитанные данные графа")
    return nodes, edges


def check_export(export, positions, edges):
    nodes = export["nodes"]
    for key in nodes.keys() - {"root"}:
        n = nodes[key]
        group = export["groups"][str(n["group"])]
        x, y, orbit, index = positions[key]
        if (n["orbit"], n["orbitIndex"]) != (orbit, index):
            raise ValueError(f"Изменилась орбита {key}")
        if abs(x-group["x"]) > .06 or abs(y-group["y"]) > .06:
            raise ValueError(f"Смещение группы {key}")
    links = {(k, v) for k, n in nodes.items() if k != "root" for v in n["out"]}
    if links - edges != {("37084", "58815")}:
        raise ValueError(f"Изменились связи экспорта {links - edges}")
    extra = edges - links
    if len(extra) != 8 or len(positions.keys() - nodes.keys()) != 23:
        raise ValueError("Изменились служебные позиции клиента")
    if any(a in nodes and b in nodes for a, b in extra):
        raise ValueError("В экспорте пропущена связь между доступными позициями")
    print(f"Проверено позиций экспорта {len(nodes)-1}, рёбер клиента {len(edges)}")


def check_tree(export, tree, edges, size):
    if len(tree) != size:
        raise ValueError(f"Получено {len(tree)} позиций вместо {size}")
    adjacent = {k: set() for k in tree}
    for a, b in edges:
        if a not in tree or b not in tree:
            continue
        # Восхождение выбирают отдельно от прокладки маршрута.
        if export[a].get("ascendancyId") != export[b].get("ascendancyId"):
            continue
        adjacent[a].add(int(b))
        adjacent[b].add(int(a))
    for k, node in tree.items():
        if any(node[key] != export[k][key] for key in ("id", "x", "y")):
            raise ValueError(f"Позиция {k} расходится с экспортом")
        if sorted(adjacent[k]) != sorted(node["edges"]):
            raise ValueError(f"Связи {k} расходятся с клиентом")
    print(f"Сверены координаты и маршруты для {size} позиций")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("graph", type=Path)
    parser.add_argument("export", type=Path)
    args = parser.parse_args()
    with args.graph.open("rb") as source:
        positions, edges = read_graph(source)
    export = json.loads(args.export.read_bytes())
    check_export(export, positions, edges)
    with gzip.open(NATIVE / "tree.json.gz") as source:
        tree = json.load(source)["nodes"]
    check_tree(export["nodes"], tree, edges, 4788)
    with gzip.open(NATIVE / "oracle.json.gz") as source:
        tree.update(json.load(source))
    check_tree(export["nodes"], tree, edges, 4964)


if __name__ == "__main__":
    main()
