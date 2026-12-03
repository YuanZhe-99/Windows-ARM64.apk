"""Extract and fingerprint SDK 33 DEX boot jars and ICU/time-zone data."""

import hashlib
import json
import subprocess
import sys
import zipfile
from pathlib import Path


FILES = {
    "art.capex": [f"javalib/{name}.jar" for name in
                  ("core-oj", "core-libart", "okhttp", "bouncycastle", "apache-xml")],
    "conscrypt.capex": ["javalib/conscrypt.jar"],
    "i18n.apex": ["javalib/core-icu4j.jar", "etc/icu/icudt70l.dat"],
    "tzdata.apex": ["etc/icu/icu_tzdata.dat", "etc/tz/telephonylookup.xml", "etc/tz/tz_version",
                    "etc/tz/tzdata", "etc/tz/tzlookup.xml"],
}


def main(apex, output):
    """Copy the stable file allowlist and verify runtime JARs contain DEX."""
    output.mkdir()
    receipt = {}
    for module, names in FILES.items():
        package = apex / module / "payload.img"
        for name in names:
            relative = Path("apex") / f"com.android.{module.split('.')[0]}" / name
            target = output / relative
            target.parent.mkdir(parents=True, exist_ok=True)
            subprocess.run(["debugfs", "-R", f"dump /{name} {target}", str(package)], check=True)
            if not target.stat().st_size:
                raise ValueError(f"Empty payload: {name}")
            if target.suffix == ".jar":
                with zipfile.ZipFile(target) as bundle:
                    with bundle.open("classes.dex") as dex:
                        if not dex.read(8).startswith(b"dex\n"):
                            raise ValueError(f"Invalid runtime DEX: {name}")
                    if bundle.testzip() is not None:
                        raise ValueError(f"CRC mismatch: {name}")
            with target.open("rb") as source:
                digest = hashlib.file_digest(source, "sha256").hexdigest()
            receipt[str(relative)] = {"bytes": target.stat().st_size, "sha256": digest}
    (output / "receipt.json").write_text(json.dumps(receipt, indent=2) + "\n")
    print(f"Verified {len(receipt)} DEX and data inputs from the public SDK image.")


if __name__ == "__main__":
    main(*(Path(argument) for argument in sys.argv[1:]))
