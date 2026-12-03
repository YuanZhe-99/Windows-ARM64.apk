"""Assemble a pristine public AOSP tree and apply only the high-heap overlays."""

import hashlib
import json
import subprocess
import sys
import tarfile
from pathlib import Path

from check_public_patches import verify


def main(upstream, archives, archive_lock, destination):
    """Stage verified archives into a new case-sensitive directory and patch ART."""
    lock = json.loads((upstream / "sources.lock.json").read_text())
    hashes = json.loads(archive_lock.read_text())
    destination.mkdir()
    subprocess.run(["git", "init", "--quiet"], cwd=destination, check=True)
    links = []
    for project in lock["projects"]:
        name = project.replace("/", "-") + ".tar.gz"
        archive = archives / name
        verify(archive, hashes[name])
        target = destination / project
        target.mkdir(parents=True)
        with tarfile.open(archive) as bundle:
            members = bundle.getmembers()
            bundle.extractall(target, (member for member in members if not member.issym()), filter="data")
            links.extend((target / member.name, member.linkname) for member in members if member.issym())
        print(f"verified and extracted {project}", flush=True)

    for path, link in links:
        if (Path(link).is_absolute() or not path.parent.resolve().is_relative_to(destination) or
                not (path.parent / link).resolve().is_relative_to(destination)):
            raise ValueError(f"Symlink outside source tree: {path}")
        path.parent.mkdir(parents=True, exist_ok=True)
        path.symlink_to(link)

    for record in lock["source_patches"]:
        patch = upstream / record["file"]
        # A Windows checkout may translate the pinned text patches to CRLF.
        contents = patch.read_bytes().replace(b"\r\n", b"\n")
        if hashlib.sha256(contents).hexdigest() != record["sha256"]:
            raise ValueError(f"SHA-256 mismatch: {patch}")
        if patch.parent.name == "highheap":
            command = ["git", "-c", "core.autocrlf=false", "apply", "-p2"]
            subprocess.run(command + ["--check"], input=contents, cwd=destination, check=True)
            subprocess.run(command, input=contents, cwd=destination, check=True)

    manifest = json.loads((upstream / "patches/darwin/manifest.json").read_text())
    for item in manifest["files"]:
        verify(destination / item["path"], item["before_sha256"])
    print(f"All {len(manifest['files'])} pre-Darwin hashes match the high-heap baseline.")


if __name__ == "__main__":
    main(*(Path(argument).resolve() for argument in sys.argv[1:]))
