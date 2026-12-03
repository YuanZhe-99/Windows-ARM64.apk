"""Build the audited ART ARM64 memcmp leaf and inventory managed COFF blockers."""

import argparse
import hashlib
import json
import re
import subprocess
from pathlib import Path


def digest(path):
    """Returns the SHA-256 of a source or generated artifact."""
    return hashlib.sha256(path.read_bytes()).hexdigest()


def normalize(clang, runtime, generated, source, out):
    """Expands ART assembler macros via Clang's text streamer."""
    preprocessed = out / (source.stem + ".preprocessed.s")
    normalized = out / (source.stem + ".normalized.s")
    include = [runtime, runtime.parent / "libartbase", generated]
    subprocess.run([clang, "--target=aarch64-pc-windows-msvc", "-E", "-P", "-x", "assembler-with-cpp",
                    "-DART_HEAP_BASE_RELATIVE=1", "-DART_DEFAULT_GC_TYPE_IS_SS=1", "-DNDEBUG",
                    *[f"-I{p}" for p in include], str(source), "-o", str(preprocessed)], check=True)
    subprocess.run([clang, "-cc1as", "-triple", "aarch64-linux-gnu", "-filetype", "asm",
                    str(preprocessed), "-o", str(normalized)], check=True)
    return normalized.read_text()


def emit_leaf(clang, source, out, name, text):
    """Admits only self-contained leaf routines with no stack or nonvolatile register use."""
    instructions = [line.strip() for line in text.splitlines() if re.match(r"^\s+[a-z][a-z0-9.]*\s", line)]
    instructions = "\n".join(instructions)
    if re.search(r"\b(?:sp|wsp|[wx](?:18|19|2[0-9]|30)|[dsqv](?:[89]|1[0-5]))\b", instructions) or re.search(
            r"(?m)^(?:bl|blr|br)\b", instructions):
        raise ValueError(f"{name} is no longer a host-compatible leaf")
    labels = set(re.findall(r"(?m)^([\w.$]+):", text))
    for branch in re.findall(r"(?m)^\s*(?:b(?:\.[a-z]+)?|cbn?z|tbn?z)\s+.*?([.\w]+)(?:\s*//[^\n]*)?$", text):
        if branch not in labels:
            raise ValueError(f"{name} branches outside the leaf: {branch}")
    coff = re.sub(r"(?m)^\s*\.(?:type|size|hidden|cfi_startproc|cfi_endproc)\b[^\n]*", "", text)
    if re.search(r"(?m)^\s*\.cfi_", coff):
        raise ValueError(f"{name} unexpected unwind directives")
    output = out / (name + ".coff.S")
    output.write_text(source.read_text().split("*/", 1)[0] + "*/\n.text\n" + coff)
    obj = out / (name + ".obj")
    subprocess.run([clang, "--target=aarch64-pc-windows-msvc", "-c", str(output), "-o", str(obj)], check=True)
    return digest(obj)


def main(args):
    """Emits a tested leaf object and retains managed relocation/unwind evidence."""
    runtime = args.aosp / "art/runtime"
    arm64 = runtime / "arch/arm64"
    args.output.mkdir(parents=True, exist_ok=True)
    rows = []
    for name in ("memcmp16_arm64", "jni_entrypoints_arm64", "quick_entrypoints_arm64"):
        source = arm64 / (name + ".S")
        text = normalize(args.clang, runtime, args.generated, source, args.output)
        instructions = [line.strip() for line in text.splitlines() if re.match(r"^\s+[a-z][a-z0-9.]*\s", line)]
        row = {"source": source.name, "sha256": digest(source),
               "stack_instructions": sum(bool(re.search(r"\b(?:sp|wsp)\b", line)) for line in instructions),
               "indirect_calls": sum(line.startswith("blr") for line in instructions),
               "cfi_directives": len(re.findall(r"^\s*\.cfi_", text, re.MULTILINE)),
               "platform_register_instructions": sum(bool(re.search(r"\b[wx]18\b", line)) for line in instructions)}
        if name == "memcmp16_arm64":
            row["coff_sha256"] = emit_leaf(args.clang, source, args.output, name, text)
        if name == "quick_entrypoints_arm64":
            leaf = re.search(r"(?ms)^\s*\.globl\s+art_quick_indexof\b.*?^\s*\.size\s+art_quick_indexof[^\n]*", text)
            if not leaf:
                raise ValueError("Could not find the pinned art_quick_indexof routine")
            row["indexof_coff_sha256"] = emit_leaf(args.clang, source, args.output, "art_quick_indexof", leaf[0])
        rows.append(row)
    (args.output / "receipt.json").write_text(json.dumps(rows, indent=2) + "\n")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--clang", required=True)
    for option in ("aosp", "generated", "output"):
        parser.add_argument("--" + option, required=True, type=Path)
    main(parser.parse_args())
