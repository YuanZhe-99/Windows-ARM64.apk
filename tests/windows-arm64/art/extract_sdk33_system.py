"""Extract the system logical partition from the verified SDK 33 ARM64 image."""

import hashlib
import struct
import sys
from pathlib import Path


def read_at(image, offset, length):
    """Read a complete extent or reject the truncated image."""
    image.seek(offset)
    data = image.read(length)
    if len(data) != length:
        raise ValueError(f"Truncated range at {offset}")
    return data


def system_extent(image):
    """Locate the single-device linear system extent in this SDK image."""
    sector = 512
    gpt = read_at(image, sector, sector)
    if gpt[:8] != b"EFI PART":
        raise ValueError("Missing GPT")
    entries, count, width = struct.unpack_from("<QII", gpt, 72)
    if width != 128 or count != 128:
        raise ValueError("Unexpected GPT entry layout")
    for i in range(count):
        entry = read_at(image, entries * sector + i * width, width)
        if entry[56:].decode("utf-16le").rstrip("\0") == "super":
            super_offset = struct.unpack_from("<Q", entry, 32)[0] * sector
            break
    else:
        raise ValueError("Missing super partition")
    header_offset = super_offset + 3 * 4096
    start = read_at(image, header_offset, 128)
    magic, major, minor, header_size = struct.unpack_from("<IHHI", start)
    if magic != 0x414C5030 or major != 10 or minor > 2 or header_size not in (128, 256):
        raise ValueError("Unsupported super metadata header")
    header = read_at(image, header_offset, header_size)
    if hashlib.sha256(header[:12] + bytes(32) + header[44:]).digest() != header[12:44]:
        raise ValueError("Super metadata header checksum mismatch")
    tables_size = struct.unpack_from("<I", header, 44)[0]
    if tables_size > 1024 * 1024:
        raise ValueError("Unexpected super metadata size")
    tables = read_at(image, header_offset + header_size, tables_size)
    if hashlib.sha256(tables).digest() != header[48:80]:
        raise ValueError("Super metadata table checksum mismatch")
    parts, count, width, extents, extent_count, extent_width = struct.unpack_from("<6I", header, 80)
    if width != 52 or extent_width != 24 or parts + count * width > len(tables) or extents + extent_count * extent_width > len(tables):
        raise ValueError("Unexpected super metadata table layout")
    for i in range(count):
        name, _, first, size, _ = struct.unpack_from("<36s4I", tables, parts + i * width)
        if name.rstrip(b"\0") not in (b"system", b"system_a"):
            continue
        if size != 1 or first >= extent_count:
            raise ValueError("Expected one system extent")
        sectors, target, start_sector, device = struct.unpack_from("<QIQI", tables, extents + first * extent_width)
        if target != 0 or device != 0:
            raise ValueError("Expected a linear extent on the same device")
        return super_offset + start_sector * sector, sectors * sector
    raise ValueError("Missing logical system partition")


def main(source, destination):
    """Copy only the system extent into a new raw filesystem image."""
    with source.open("rb") as image:
        offset, size = system_extent(image)
        if offset + size > source.stat().st_size:
            raise ValueError("System extent exceeds disk image")
        print(f"system offset={offset} bytes={size}", flush=True)
        with destination.open("xb") as output:
            while size:
                chunk = min(size, 4 * 1024 * 1024)
                output.write(read_at(image, offset, chunk))
                offset += chunk
                size -= chunk


if __name__ == "__main__":
    main(*(Path(argument) for argument in sys.argv[1:]))
