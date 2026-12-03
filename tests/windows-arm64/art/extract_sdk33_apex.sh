#!/bin/sh
set -eu

system=$(realpath "$1")
mkdir "$2"
cd "$2"
for name in art.capex conscrypt.capex i18n.apex tzdata.apex; do
    mkdir "$name"
    debugfs -R "dump /system/apex/com.android.$name $name/package" "$system"
    case "$name" in
        *.capex) unzip -p "$name/package" original_apex > "$name/expanded.apex" ;;
        *) cp "$name/package" "$name/expanded.apex" ;;
    esac
    unzip -p "$name/expanded.apex" apex_payload.img > "$name/payload.img"
done
