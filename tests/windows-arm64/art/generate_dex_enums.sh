#!/bin/sh
set -eu
out=$(realpath "$(dirname "$0")")/generated_dex_enums.cc
cd "$1"
python3 art/tools/generate_operator_out.py art/libdexfile \
    art/libdexfile/dex/dex_file.h art/libdexfile/dex/dex_file_layout.h \
    art/libdexfile/dex/dex_instruction.h art/libdexfile/dex/dex_instruction_utils.h \
    art/libdexfile/dex/invoke_type.h > "$out.pending"
mv "$out.pending" "$out"
