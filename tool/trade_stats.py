"""Сборка локального справочника из двух ответов GGG без сетевых обращений."""
import gzip
import hashlib
import json
from pathlib import Path
import sys


def load(path):
    raw = Path(path).read_bytes()
    print(path, hashlib.sha256(raw).hexdigest())
    # Варианты знака и склонения одной характеристики имеют общий ID.
    result = {}
    for group in json.loads(raw)["result"]:
        for item in group["entries"]:
            key, text = item["id"], item["text"]
            if not key.startswith(group["id"] + ".") or not text:
                raise ValueError(key)
            result.setdefault(key, text)
    return result


def pack(en, ru, output):
    if not en or en.keys() != ru.keys():
        raise ValueError("Разные версии каталога GGG")
    entries = [(key, name, ru[key]) for key, name in en.items()]
    raw = json.dumps(entries, ensure_ascii=False, separators=(",", ":")).encode()
    Path(output).write_bytes(gzip.compress(raw, compresslevel=9, mtime=0))


if __name__ == "__main__":
    pack(load(sys.argv[1]), load(sys.argv[2]), sys.argv[3])
