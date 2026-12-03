#!/bin/sh
set -eu
out=$(realpath "$(dirname "$0")")/generated_runtime_enums.cc
upstream=$(realpath "$1")
cd "$2"
python3 "$upstream/tools/build/blueprint.py" art/runtime/Android.bp art_operator_srcs > "$out.inputs"
python3 -c 'import json, pathlib, subprocess, sys
out = pathlib.Path(sys.argv[1]); headers = json.loads(pathlib.Path(str(out) + ".inputs").read_text())
result = subprocess.run([sys.executable, "art/tools/generate_operator_out.py", "art/runtime", *["art/runtime/" + h for h in headers]], check=True, capture_output=True)
out.write_bytes(result.stdout)' "$out"
