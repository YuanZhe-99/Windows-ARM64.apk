#include "ziparchive/zip_archive.h"

#include <algorithm>
#include <cstdlib>
#include <cstring>
#include <limits>
#include <memory>
#include <new>

#include "unzip.h"
#include <windows.h>
#include <io.h>

/// Owns a minizip reader over caller-owned, immutable JAR bytes.
struct ZipArchive {
    const unsigned char* bytes;
    size_t size;
    size_t position{};
    unzFile file{};
    const void* owned_view{};
};

namespace {
/// Opens the single read-only stream associated with the archive.
voidpf Open(voidpf opaque, const void*, int mode) {
    return (mode & ZLIB_FILEFUNC_MODE_READWRITEFILTER) == ZLIB_FILEFUNC_MODE_READ ? opaque : nullptr;
}

/// Copies available bytes from the read-only stream.
uLong Read(voidpf, voidpf stream, void* output, uLong requested) {
    auto& archive = *static_cast<ZipArchive*>(stream);
    const auto count = std::min<size_t>(requested, archive.size - archive.position);
    std::memcpy(output, archive.bytes + archive.position, count);
    archive.position += count;
    return static_cast<uLong>(count);
}

/// Reports the position of the read-only stream.
ZPOS64_T Tell(voidpf, voidpf stream) { return static_cast<ZipArchive*>(stream)->position; }

/// Seeks within the supplied memory range.
long Seek(voidpf, voidpf stream, ZPOS64_T offset, int origin) {
    auto& archive = *static_cast<ZipArchive*>(stream);
    const auto start = origin == ZLIB_FILEFUNC_SEEK_SET ? 0u :
        origin == ZLIB_FILEFUNC_SEEK_CUR ? archive.position : archive.size;
    const auto delta = static_cast<int64_t>(offset);
    if (origin != ZLIB_FILEFUNC_SEEK_SET && origin != ZLIB_FILEFUNC_SEEK_CUR &&
        origin != ZLIB_FILEFUNC_SEEK_END) return -1;
    const auto pos = static_cast<int64_t>(start);
    if (delta < -pos || delta > static_cast<int64_t>(archive.size) - pos) return -1;
    archive.position = static_cast<size_t>(pos + delta);
    return 0;
}

/// Reports that closing the borrowed stream requires no OS operation.
int Close(voidpf, voidpf) { return 0; }

/// Reports that the memory stream has no pending I/O error.
int Error(voidpf, voidpf) { return 0; }
}

/// Opens a caller-owned immutable JAR with the r84 in-memory archive interface.
int32_t OpenArchiveFromMemory(const void* bytes, size_t size, const char*, ZipArchiveHandle* handle) {
    if (!handle) return UNZ_PARAMERROR;
    *handle = nullptr;
    if (!bytes || !size || size > INT64_MAX) return UNZ_PARAMERROR;
    std::unique_ptr<ZipArchive> archive(new (std::nothrow) ZipArchive{static_cast<const unsigned char*>(bytes), size});
    if (!archive) return UNZ_INTERNALERROR;
    zlib_filefunc64_def io{Open, Read, nullptr, Tell, Seek, Close, Error, archive.get()};
    archive->file = unzOpen2_64(nullptr, &io);
    if (!archive->file) return UNZ_BADZIPFILE;
    *handle = archive.release();
    return UNZ_OK;
}

/// Closes the in-memory reader and leaves the borrowed bytes with their owner.
void CloseArchive(ZipArchiveHandle archive) {
    if (!archive) return;
    unzClose(archive->file);
    if (archive->owned_view) UnmapViewOfFile(archive->owned_view);
    delete archive;
}

namespace {
/// Maps the entire immutable JAR and transfers view ownership to the ZIP reader.
int32_t OpenHandle(HANDLE file, const char* label, ZipArchiveHandle* result) {
    LARGE_INTEGER length{};
    if (!GetFileSizeEx(file, &length) || length.QuadPart <= 0 || length.QuadPart > 256LL * 1024 * 1024) {
        return UNZ_BADZIPFILE;
    }
    HANDLE mapping = CreateFileMappingW(file, nullptr, PAGE_READONLY, 0, 0, nullptr);
    if (!mapping) return UNZ_ERRNO;
    const void* view = MapViewOfFile(mapping, FILE_MAP_READ, 0, 0, 0);
    CloseHandle(mapping);
    if (!view) return UNZ_ERRNO;
    const int32_t status = OpenArchiveFromMemory(view, static_cast<size_t>(length.QuadPart), label, result);
    if (status == UNZ_OK) (*result)->owned_view = view;
    else UnmapViewOfFile(view);
    return status;
}
}

/// Opens a UTF-8 JAR path as a read-only section view.
int32_t OpenArchive(const char* path, ZipArchiveHandle* result) {
    if (!result) return UNZ_PARAMERROR;
    *result = nullptr;
    wchar_t wide[32768];
    if (!path || !MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS, path, -1, wide, ARRAYSIZE(wide))) {
        return UNZ_PARAMERROR;
    }
    HANDLE file = CreateFileW(wide, GENERIC_READ, FILE_SHARE_READ | FILE_SHARE_DELETE, nullptr,
                             OPEN_EXISTING, FILE_ATTRIBUTE_NORMAL, nullptr);
    if (file == INVALID_HANDLE_VALUE) return UNZ_ERRNO;
    const int32_t status = OpenHandle(file, path, result);
    CloseHandle(file);
    return status;
}

/// Opens a borrowed or transferred CRT descriptor without changing its current offset.
int32_t OpenArchiveFd(const int fd, const char* label, ZipArchiveHandle* result, bool assume_ownership) {
    if (!result || fd < 0) return UNZ_PARAMERROR;
    *result = nullptr;
    const auto file = reinterpret_cast<HANDLE>(_get_osfhandle(fd));
    if (file == INVALID_HANDLE_VALUE) return UNZ_PARAMERROR;
    const int32_t status = OpenHandle(file, label, result);
    if (assume_ownership) _close(fd);
    return status;
}

/// Reports that the Windows reader exposes a mapped byte stream, with no CRT fd for direct member mapping.
int GetFileDescriptor(ZipArchiveHandle) { return -1; }

/// Finds one boot JAR entry and retains its exact central-directory position.
int32_t FindEntry(const ZipArchiveHandle archive, std::string_view name, ZipEntry* entry) {
    if (!archive || !entry || name.empty() || name.size() >= 256 || name.find('\0') != name.npos) return UNZ_PARAMERROR;
    char filename[256]{};
    std::memcpy(filename, name.data(), name.size());
    int status = unzLocateFile(archive->file, filename, 1);
    if (status != UNZ_OK) return status;
    unz_file_info64 metadata{};
    unz64_file_pos position{};
    status = unzGetCurrentFileInfo64(archive->file, &metadata, nullptr, 0, nullptr, 0, nullptr, 0);
    if (status == UNZ_OK) status = unzGetFilePos64(archive->file, &position);
    if (status != UNZ_OK) return status;
    constexpr uint64_t max_dex_bytes = 256ULL * 1024 * 1024;
    if ((metadata.flag & 1) || metadata.uncompressed_size > max_dex_bytes || metadata.compressed_size > UINT32_MAX ||
        metadata.compressed_size > archive->size || position.pos_in_zip_directory > INT64_MAX ||
        (metadata.compression_method != kCompressStored && metadata.compression_method != kCompressDeflated)) {
        return UNZ_BADZIPFILE;
    }
    *entry = {};
    entry->method = static_cast<uint16_t>(metadata.compression_method);
    entry->crc32 = static_cast<uint32_t>(metadata.crc);
    entry->compressed_length = static_cast<uint32_t>(metadata.compressed_size);
    entry->uncompressed_length = static_cast<uint32_t>(metadata.uncompressed_size);
    entry->offset = static_cast<off64_t>(position.pos_in_zip_directory);
    return UNZ_OK;
}

/// Inflates the selected DEX and checks its length and ZIP CRC before returning.
int32_t ExtractToMemory(ZipArchiveHandle archive, const ZipEntry* entry, uint8_t* output, size_t size) {
    if (!archive || !entry || !output || size != entry->uncompressed_length || entry->offset < 0) return UNZ_PARAMERROR;
    int status = unzSetOffset64(archive->file, static_cast<ZPOS64_T>(entry->offset));
    if (status != UNZ_OK) return status;
    status = unzOpenCurrentFile(archive->file);
    if (status != UNZ_OK) return status;
    size_t read = 0;
    while (read < size) {
        status = unzReadCurrentFile(archive->file, output + read, static_cast<unsigned>(std::min<size_t>(size - read, 64 * 1024)));
        if (status <= 0) break;
        read += static_cast<size_t>(status);
    }
    if (read == size) {
        unsigned char excess{};
        status = unzReadCurrentFile(archive->file, &excess, 1);
        if (status > 0) status = UNZ_BADZIPFILE;
    }
    const int close = unzCloseCurrentFile(archive->file);
    if (status < 0) return status;
    return read == size ? close : UNZ_BADZIPFILE;
}

/// Inflates and verifies a bounded entry before writing it to the caller's descriptor.
int32_t ExtractEntryToFile(ZipArchiveHandle archive, const ZipEntry* entry, int fd) {
    if (!archive || !entry || !entry->uncompressed_length || entry->uncompressed_length > 256U * 1024 * 1024 || fd < 0) {
        return UNZ_PARAMERROR;
    }
    std::unique_ptr<uint8_t[]> bytes(new (std::nothrow) uint8_t[entry->uncompressed_length]);
    if (!bytes) return UNZ_INTERNALERROR;
    int32_t status = ExtractToMemory(archive, entry, bytes.get(), entry->uncompressed_length);
    if (status != UNZ_OK) return status;
    size_t written = 0;
    while (written < entry->uncompressed_length) {
        int count = _write(fd, bytes.get() + written, static_cast<unsigned>(entry->uncompressed_length - written));
        if (count <= 0) return UNZ_ERRNO;
        written += static_cast<size_t>(count);
    }
    return UNZ_OK;
}

/// Provides diagnostics for the memory-only ZipArchive operations.
const char* ErrorCodeString(int32_t status) {
    switch (status) {
        case UNZ_OK: return "success";
        case UNZ_END_OF_LIST_OF_FILE: return "ZIP entry not found";
        case UNZ_PARAMERROR: return "invalid ZIP argument";
        case UNZ_BADZIPFILE: return "unsupported or damaged ZIP archive";
        case UNZ_CRCERROR: return "ZIP CRC mismatch";
        default: return "ZIP read or allocation failed";
    }
}
