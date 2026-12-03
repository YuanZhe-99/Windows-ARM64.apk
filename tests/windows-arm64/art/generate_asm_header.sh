#!/bin/sh
set -eu
build=$(realpath "$(dirname "$0")")/host-build
mkdir -p "$build/generated"
python3 "$1/art/tools/cpp-define-generator/make_header.py" "$build/asm_defines.s" > "$build/generated/asm_defines.h.pending"
test -s "$build/generated/asm_defines.h.pending"
mv "$build/generated/asm_defines.h.pending" "$build/generated/asm_defines.h"
