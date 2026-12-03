"""Reconstruct the files touched by art-darwin overlays from public AOSP."""

import base64
import hashlib
import json
import re
import subprocess
import sys
from concurrent.futures import ThreadPoolExecutor
from functools import partial
from pathlib import Path
from urllib.request import urlopen


def verify(path, expected):
    """Compare file bytes with the upstream SHA-256 lock."""
    with path.open("rb") as source:
        digest = hashlib.file_digest(source, "sha256").hexdigest()
    if digest != expected:
        raise ValueError(f"SHA-256 mismatch: {path}")


def main(upstream, destination):
    """Verify patches and their file results against exact public revisions."""
    lock = json.loads((upstream / "sources.lock.json").read_text())
    manifest = json.loads((upstream / "patches/darwin/manifest.json").read_text())
    destination.mkdir()
    subprocess.run(["git", "init", "--quiet"], cwd=destination, check=True)
    pristine = {}
    created = set()
    overlays = []
    for patch in lock["source_patches"]:
        path = upstream / patch["file"]
        verify(path, patch["sha256"])
        high_heap = path.parent.name == "highheap"
        overlays.append((path, 2 if high_heap else 1))
        for change in re.split(r"(?m)^diff --git ", path.read_text())[1:]:
            old = re.search(r"(?m)^--- (\S+)$", change)[1]
            new = re.search(r"(?m)^\+\+\+ (\S+)$", change)[1]
            if old == "/dev/null":
                created.add(new.removeprefix("b/").removeprefix("source/"))
                continue
            relative = old.removeprefix("a/").removeprefix("source/")
            if relative in created:
                continue
            project = max((p for p in lock["projects"] if relative.startswith(p + "/")), key=len)
            record = lock["projects"][project]
            file = relative.removeprefix(project + "/")
            pristine[relative] = f"{record['remote']}/+/{record['revision']}/{file}?format=TEXT"

    with ThreadPoolExecutor(max_workers=8) as workers:
        files = list(workers.map(partial(retrieve, destination), sorted(pristine.items())))
    for path, strip in overlays:
        if strip == 1:
            for item in manifest["files"]:
                verify(destination / item["path"], item["before_sha256"])
        command = ["git", "-c", "core.autocrlf=false", "apply", f"-p{strip}", str(path)]
        subprocess.run(command + ["--check"], cwd=destination, check=True)
        subprocess.run(command, cwd=destination, check=True)
    for item in manifest["files"]:
        verify(destination / item["path"], item["after_sha256"])
    for name, digest in lock["shared_probe"]["source"].items():
        verify(upstream / name, digest)
    receipt = {"public_pristine_files": files, "verified_final_files": len(manifest["files"]),
               "verified_patches": len(overlays), "verified_fixture_sources": len(lock["shared_probe"]["source"])}
    (destination / "receipt.json").write_text(json.dumps(receipt, indent=2) + "\n")
    print(f"Verified {len(files)} pristine files, {len(overlays)} overlays and "
          f"{len(manifest['files'])} final hashes")


def retrieve(destination, item):
    """Download a single pristine file and record its provenance."""
    name, url = item
    path = destination / name
    with urlopen(url, timeout=25) as response:
        data = base64.b64decode(response.read())
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_bytes(data)
    return {"file": name, "source": url, "sha256": hashlib.sha256(data).hexdigest()}


if __name__ == "__main__":
    main(*(Path(argument).resolve() for argument in sys.argv[1:]))
