#include "base/mem_map.h"

#include <windows.h>
#include <io.h>
#include <cerrno>
#include <cstdint>
#include <cstring>
#include <limits>

#include "base/mman.h"
#include "mem_map_windows_api.h"

namespace art {
namespace {
DWORD granularity;
DWORD page_size;
std::mutex mappings_mutex;

/// Records the OS allocation base and caller-visible length of a mapping.
struct Mapping { void* allocation; size_t length; bool file; };
std::map<void*, Mapping> mappings;
constexpr uintptr_t heap_base = 0x7000000000ULL;
constexpr size_t heap_size = 1ULL << 32;

/// Reports an error through ART's mmap contract.
void* MapFailure(int error) {
    errno = error;
    return MAP_FAILED;
}

/// Registers ownership for exact unmapping, releasing the allocation if registration fails.
void* RecordMapping(void* address, Mapping mapping) {
    try {
        std::lock_guard lock(mappings_mutex);
        if (mappings.emplace(address, mapping).second) return address;
    } catch (const std::bad_alloc&) {
    }
    if (mapping.file) UnmapViewOfFile(mapping.allocation);
    else VirtualFree(mapping.allocation, 0, MEM_RELEASE);
    return MapFailure(ENOMEM);
}

/// Converts supported interpreter protections to their Win32 equivalents.
DWORD Protection(int prot) {
    switch (prot) {
        case PROT_NONE: return PAGE_NOACCESS;
        case PROT_READ: return PAGE_READONLY;
        case PROT_READ | PROT_WRITE: return PAGE_READWRITE;
        default: return 0;
    }
}

/// Maps a free heap subrange, or decommits it when ART returns it to the window.
void* MapHeapPages(void* address, size_t length, int prot, DWORD protection) {
    std::lock_guard lock(mappings_mutex);
    auto owner = mappings.find(reinterpret_cast<void*>(heap_base));
    const auto begin = reinterpret_cast<uintptr_t>(address);
    if (owner == mappings.end() || owner->second.file || owner->second.length != heap_size ||
        begin < heap_base + page_size || begin >= heap_base + heap_size ||
        (begin - heap_base) % page_size || length % page_size || length > heap_base + heap_size - begin) {
        return MapFailure(EINVAL);
    }
    if (prot == PROT_NONE) {
        return VirtualFree(address, length, MEM_DECOMMIT) ? address : MapFailure(EINVAL);
    }
    MEMORY_BASIC_INFORMATION info{};
    if (!VirtualQuery(address, &info, sizeof(info)) || info.State != MEM_RESERVE || info.RegionSize < length) {
        return MapFailure(ENOTSUP);
    }
    void* mapping = VirtualAlloc(address, length, MEM_COMMIT, protection);
    return mapping ? mapping : MapFailure(ENOMEM);
}
}

bool WinArtProtect(void* address, size_t length, int prot) {
    DWORD protection = Protection(prot);
    DWORD old{};
    if (protection && VirtualProtect(address, length, protection, &old)) return true;
    if (protection && prot != PROT_NONE) {
        MEMORY_BASIC_INFORMATION info{};
        if (VirtualQuery(address, &info, sizeof(info)) && info.State == MEM_RESERVE &&
            info.RegionSize >= length && reinterpret_cast<uintptr_t>(info.AllocationBase) == heap_base) {
            if (VirtualAlloc(address, length, MEM_COMMIT, protection)) return true;
        }
    }
    errno = protection ? EACCES : ENOTSUP;
    return false;
}

bool WinArtDiscardPrivate(void* address, size_t length) {
    const auto start = reinterpret_cast<uintptr_t>(address);
    if (!length) return true;
    if (!page_size || !start || start % page_size || length % page_size || length > UINTPTR_MAX - start) {
        errno = EINVAL;
        return false;
    }
    // Validate the whole range first. File views and guard pages retain their original semantics.
    for (auto current = start; current < start + length;) {
        MEMORY_BASIC_INFORMATION info{};
        if (!VirtualQuery(reinterpret_cast<void*>(current), &info, sizeof(info)) ||
            info.State != MEM_COMMIT || info.Type != MEM_PRIVATE || info.Protect != PAGE_READWRITE) {
            errno = ENOTSUP;
            return false;
        }
        current += info.RegionSize;
    }
    // MEM_RESET allows old bytes to survive. The ART callers require zeroes on return.
    std::memset(address, 0, length);
    return true;
}

bool WinArtPrefetch(void* address, size_t length) {
    if (!length) return true;
    WIN32_MEMORY_RANGE_ENTRY range{address, length};
    if (PrefetchVirtualMemory(GetCurrentProcess(), 1, &range, 0)) return true;
    errno = EINVAL;
    return false;
}

bool WinArtSyncFile(void* address, size_t length) {
    MEMORY_BASIC_INFORMATION info{};
    return length && VirtualQuery(address, &info, sizeof(info)) && info.Type == MEM_MAPPED &&
           FlushViewOfFile(address, length);
}

/// Records the alignment required by Windows reservations and file views.
void MemMap::TargetMMapInit() {
    SYSTEM_INFO info{};
    GetNativeSystemInfo(&info);
    granularity = info.dwAllocationGranularity;
    page_size = info.dwPageSize;
}

/// Maps an independent anonymous allocation or file view on the interpreter host.
void* MemMap::TargetMMap(void* start, size_t len, int prot, int flags, int fd, int64_t fd_off) {
    if (!len || fd_off < 0 || (flags & ~(MAP_PRIVATE | MAP_SHARED | MAP_ANONYMOUS | MAP_FIXED)) ||
        ((flags & (MAP_SHARED | MAP_PRIVATE)) != MAP_SHARED &&
         (flags & (MAP_SHARED | MAP_PRIVATE)) != MAP_PRIVATE)) return MapFailure(EINVAL);

    DWORD protection = Protection(prot);
    if (!protection) return MapFailure(ENOTSUP);
    if (flags & MAP_ANONYMOUS) {
        if (fd != -1 || fd_off != 0 || !(flags & MAP_PRIVATE)) return MapFailure(EINVAL);
        if (flags & MAP_FIXED) return MapHeapPages(start, len, prot, protection);
        DWORD allocation = MEM_RESERVE | MEM_COMMIT;
        if (!start && len == heap_size && prot == PROT_NONE) {
            start = reinterpret_cast<void*>(heap_base);
            allocation = MEM_RESERVE;
        }
        if (start && reinterpret_cast<uintptr_t>(start) % granularity) return MapFailure(EINVAL);
        void* mapping = VirtualAlloc(start, len, allocation, protection);
        return mapping ? RecordMapping(mapping, {mapping, len, false}) : MapFailure(ENOMEM);
    }

    if (prot == PROT_NONE || start || (flags & MAP_FIXED)) return MapFailure(ENOTSUP);
    if (fd < 0) return MapFailure(EBADF);
    auto file = reinterpret_cast<HANDLE>(_get_osfhandle(fd));
    if (file == INVALID_HANDLE_VALUE) return MapFailure(EBADF);
    LARGE_INTEGER size{};
    if (!GetFileSizeEx(file, &size) || fd_off >= size.QuadPart) return MapFailure(EINVAL);

    const auto offset = static_cast<uint64_t>(fd_off);
    const auto padding = static_cast<size_t>(offset % granularity);
    const auto aligned = offset - padding;
    const auto available = static_cast<uint64_t>(size.QuadPart) - aligned;
    if (len > (std::numeric_limits<size_t>::max)() - padding) return MapFailure(EINVAL);
    // ART rounds file views to a page. Allow only padding in the final mapped page.
    const auto rounded = (available + page_size - 1) / page_size * page_size;
    if (len + padding > rounded) return MapFailure(EINVAL);
    const auto view_size = (len + padding > available) ? 0 : len + padding;
    DWORD access = FILE_MAP_READ;
    if (prot & PROT_WRITE) {
        if (flags & MAP_PRIVATE) {
            protection = PAGE_WRITECOPY;
            access = FILE_MAP_COPY;
        } else {
            access = FILE_MAP_WRITE;
        }
    }
    HANDLE section = CreateFileMappingW(file, nullptr, protection, 0, 0, nullptr);
    if (!section) return MapFailure(EACCES);
    auto* view = static_cast<unsigned char*>(MapViewOfFile(section, access, static_cast<DWORD>(aligned >> 32),
                                                          static_cast<DWORD>(aligned), view_size));
    CloseHandle(section);
    return view ? RecordMapping(view + padding, {view, len, true}) : MapFailure(ENOMEM);
}

/// Releases the full reservation or section view created by TargetMMap.
int MemMap::TargetMUnmap(void* start, size_t len) {
    std::lock_guard lock(mappings_mutex);
    auto entry = mappings.find(start);
    if (entry != mappings.end() && entry->second.length == len) {
        const Mapping& mapping = entry->second;
        if (mapping.file ? UnmapViewOfFile(mapping.allocation) : VirtualFree(mapping.allocation, 0, MEM_RELEASE)) {
            mappings.erase(entry);
            return 0;
        }
    }
    errno = EINVAL;
    return -1;
}
}  // namespace art
