"""Подготовить свойства рун из локальных таблиц клиента 27398086."""
import hashlib
import json
from pathlib import Path
import sys


def load(folder, name, size):
    from client_catalog import Table
    raw = (folder / name).read_bytes()
    print(name, hashlib.sha256(raw).hexdigest())
    return Table(raw, size)


def read(folder):
    base = load(folder, "baseitemtypes", 365)
    ru = load(folder, "russian-baseitemtypes", 365)
    cores = load(folder, "soulcores", 98)
    props = load(folder, "soulcorestats", 96)
    stats = load(folder, "stats", 106)
    translated = ru.index()
    for i in range(props.count):
        core = props.get(i, 0)
        index = cores.get(core, 0)
        key = base.text(index)
        slot = props.get(i, 16)
        fields = props.array(i, 32)
        values = props.array(i, 48, numbers=True)
        if slot not in (0, 1, 3, 4) or not fields:
            continue
        if not key.startswith("Metadata/Items/SoulCores/"):
            continue
        yield dict(id=key.split("/")[-1], name=base.text(index, 32),
                   ru=ru.text(translated[key], 32), level=cores.get(core, 16),
                   slot=slot, stats={stats.text(k): n for k, n in zip(fields, values, strict=True)})


if __name__ == "__main__":
    sys.path.insert(0, str(Path(sys.argv[1]) / "tool"))
    result = list(read(Path(sys.argv[2])))
    Path(sys.argv[3]).write_text(json.dumps(result, ensure_ascii=False, indent=2) + "\n")
