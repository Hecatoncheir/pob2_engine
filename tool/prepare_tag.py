"""Подготовить комплект движка для автоматической публикации."""
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import tarfile
import tempfile

from tag_release import ROOT, digest, manifest, require


def archive(folder, target, binary):
    name = "engine-" + target
    file = folder / (name+".tar.gz")
    require((folder / (name+".sha256")).read_text().split() == [digest(file), file.name],
            f"Неверная сумма архива {target}")
    suffix = ".exe" if target == "windows-x64" else ""
    with tarfile.open(file) as package:
        members = [p for p in package if not p.isdir()]
        paths = {p.name.removeprefix("./"): p for p in members}
        engine, server = "pob2-engine"+suffix, "pob2mcp"+suffix
        require(set(paths) == {engine, server, "THIRD_PARTY_NOTICES.md"} and len(members) == 3 and
                all(p.isfile() for p in members), f"Изменился состав архива {target}")
        data = package.extractfile(paths[engine]).read()
        require(hashlib.sha256(data).digest() == hashlib.file_digest(package.extractfile(paths[server]), "sha256").digest(),
                f"Движок и MCP различаются в архиве {target}")
        if target == "linux-x64":
            binary.write_bytes(data)
            binary.chmod(0o700)


def prepare(folder, source, tag, commit):
    catalog = folder / "client-data.json"
    shutil.copyfile(source, catalog)
    rules = folder / "rules.yaml"
    with tempfile.TemporaryDirectory() as work:
        binary = Path(work) / "pob2-engine"
        for target in ("linux-x64", "windows-x64", "macos-arm64"):
            archive(folder, target, binary)
        env = dict(os.environ, POB2_UI_HOME=work, POB2_GAME_DATA=str(catalog))

        def run(*args):
            return subprocess.check_output([binary, *args], env=env)

        status = json.loads(run("doctor"))
        require(status["status"] == "ok" and status["commit"] == commit and "v"+status["version"] == tag,
                "Коммит или версия архива отличаются от тега")
        test = json.loads(run("rules", "test"))
        rules.write_bytes(run("rules", "export"))
        require(test["compatible"] and test["tests"] > 0 and "v"+test["version"] == tag and
                test["sha256"] == digest(rules), "Пакет правил не прошёл проверку")
    for path in (catalog, rules):
        (folder / (path.name+".sha256")).write_text(f"{digest(path)}  {path.name}\n")
    manifest(folder)


if __name__ == "__main__":
    prepare(ROOT / "release-files", ROOT / "catalog/data/ui/client-data.json",
            os.environ["GITHUB_REF_NAME"], os.environ["GITHUB_SHA"])
