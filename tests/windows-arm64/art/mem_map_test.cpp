#include "base/heap_reference.h"
#include "base/mem_map.h"
#include "base/mman.h"
#include "mem_map_windows_api.h"

#include <windows.h>
#include <winioctl.h>
#include <fcntl.h>
#include <io.h>
#include <share.h>

#include <cstdio>

namespace {
/// Tests ART's high-heap routing, reference encoding, shrink, protection and reuse.
bool TestHeap() {
    using namespace art;
    const size_t page = HeapReferencePageSize();
    const auto base = HeapReferenceBase();
    MEMORY_BASIC_INFORMATION info{};
    if (base != 0x7000000000ULL || !VirtualQuery(reinterpret_cast<void*>(base), &info, sizeof(info)) ||
        info.State != MEM_RESERVE) return false;

    std::string error;
    auto heap = MemMap::MapAnonymous("high heap", nullptr, 2 * page, PROT_READ | PROT_WRITE,
                                     true, false, nullptr, &error);
    if (!heap.IsValid()) {
        std::fprintf(stderr, "%s\n", error.c_str());
        return false;
    }
    auto* first = heap.Begin();
    const auto encoded = EncodeHeapReference(first);
    if (encoded != page || DecodeHeapReference<uint8_t>(encoded) != first) return false;
    first[page - 1] = 0x42;
    first[page] = 0x43;
    if (!heap.Protect(PROT_READ) || first[page - 1] != 0x42 ||
        !VirtualQuery(first, &info, sizeof(info)) || info.Protect != PAGE_READONLY) return false;
    if (WinArtDiscardPrivate(first, page) || !heap.Protect(PROT_READ | PROT_WRITE) || heap.Protect(PROT_EXEC) ||
        !WinArtDiscardPrivate(first, page) || first[page - 1] != 0 || first[page] != 0x43) return false;
    heap.SetSize(page);
    if (!VirtualQuery(first + page, &info, sizeof(info)) || info.State != MEM_RESERVE) return false;

    auto tail = MemMap::MapAnonymous("reuse tail", first + page, page, PROT_READ | PROT_WRITE,
                                      true, false, nullptr, &error);
    if (!tail.IsValid() || tail.Begin() != first + page || tail.Begin()[0] != 0) return false;
    heap.Reset();
    tail.Reset();
    auto joined = MemMap::MapAnonymous("coalesced", first, 2 * page, PROT_READ | PROT_WRITE,
                                        true, false, nullptr, &error);
    return joined.IsValid() && joined.Begin() == first && joined.Begin()[page - 1] == 0;
}

/// Maps a DEX-sized range from beyond the 32-bit file offset boundary.
bool TestFile() {
    wchar_t directory[MAX_PATH];
    wchar_t file[MAX_PATH];
    DWORD length = GetTempPathW(ARRAYSIZE(directory), directory);
    if (!length || length >= ARRAYSIZE(directory) || !GetTempFileNameW(directory, L"art", 0, file)) {
        return false;
    }
    int fd = -1;
    if (_wsopen_s(&fd, file, _O_RDWR | _O_BINARY | _O_TEMPORARY, _SH_DENYNO, 0) != 0) {
        DeleteFileW(file);
        return false;
    }
    auto handle = reinterpret_cast<HANDLE>(_get_osfhandle(fd));
    DWORD unused{};
    constexpr int64_t offset = (1LL << 32) + 123;
    bool passed = DeviceIoControl(handle, FSCTL_SET_SPARSE, nullptr, 0, nullptr, 0, &unused, nullptr) &&
                  _lseeki64(fd, offset, SEEK_SET) == offset && _write(fd, "ART", 3) == 3;
    if (passed) {
        std::string error;
        auto view = art::MemMap::MapFile(3, PROT_READ, MAP_PRIVATE, fd, offset, false, "sparse", &error);
        passed = view.IsValid() && std::memcmp(view.Begin(), "ART", 3) == 0;
        if (!passed) std::fprintf(stderr, "%s\n", error.c_str());
    }
    return _close(fd) == 0 && passed;
}
}  // namespace

/// Runs the actual r84 MemMap lifecycle against the Windows target implementation.
int main() {
    art::MemMap::Init();
    const bool passed = TestHeap() && TestFile();
    art::MemMap::Shutdown();
    if (!passed) return 1;
    std::puts("ART shared MemMap lifecycle PASS");
    return 0;
}
