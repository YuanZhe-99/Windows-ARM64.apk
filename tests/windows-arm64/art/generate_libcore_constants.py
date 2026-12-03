"""Extract Android Java constants with the NDK compiler without executing Android code."""

import re
import subprocess
import sys
from pathlib import Path


def main(aosp, sysroot, output):
    """Compile r84's original conditional constant list to an assembly data table."""
    source = aosp / 'libcore/luni/src/main/native/android_system_OsConstants.cpp'
    text = source.read_text()
    prefix = text[:text.index('static void initConstant(')]
    body = text.split('static void OsConstants_initConstants(JNIEnv* env, jclass c) {\n', 1)[1].split('\n}', 1)[0]
    body = re.sub(r'initConstant\(env, c, "([A-Za-z0-9_]+)", ([^;]+)\);', r'ART_CONSTANT(\1, \2);', body)
    if 'initConstant(' in body:
        raise ValueError('Unexpected r84 constant declaration')
    # Bionic implements these as libc function calls. The Windows adapter has no realtime signals.
    body = re.sub(r'^\s*ART_CONSTANT\((SIGRTMIN|SIGRTMAX), \1\);$', '', body, flags=re.MULTILINE)
    translation = prefix.replace('#include "Portability.h"', f'#include "{source.parent}/Portability.h"') + r'''
#define ART_CONSTANT(name, value) asm volatile(".ascii \">>" #name " %0<<\"" :: "i" ((int)(value)))
void EmitConstants() {
''' + body + '\n}\n'
    includes = [aosp / 'libnativehelper' / entry for entry in
                ('include', 'include_jni', 'include_platform_header_only')]
    result = subprocess.run(['clang', '--target=aarch64-linux-android33', f'--sysroot={sysroot}',
                             *[f'-I{path}' for path in includes], '-x', 'c++', '-S', '-o', '-', '-'],
                            input=translation, text=True, stdout=subprocess.PIPE, check=True)
    constants = re.findall(r'>>([A-Za-z0-9_]+) #?(-?[0-9]+)<<', result.stdout)
    if len(constants) < 300 or len(set(name for name, _ in constants)) != len(constants):
        raise ValueError(f'Unexpected Android constant set: {len(constants)}')
    generated = ''.join(f'    {{"{name}", {value}}},\n' for name, value in constants)
    output.write_text('// Generated from the pinned r84 OsConstants list using Android ARM64 headers.\n' + generated)
    print(f'Generated {len(constants)} Android ARM64 constants')


if __name__ == '__main__':
    main(*(Path(arg).resolve() for arg in sys.argv[1:]))
