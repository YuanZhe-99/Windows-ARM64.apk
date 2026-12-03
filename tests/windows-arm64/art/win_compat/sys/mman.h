#pragma once

// ART's private protection flags. Mapping and ownership use MemMap methods.
#include "base/mman.h"
#include "mem_map_windows_api.h"

#include <cerrno>

inline constexpr int MADV_DONTNEED = 4;
inline constexpr int MADV_WILLNEED = 3;
inline constexpr int MADV_RANDOM = 1;
inline constexpr int MAP_ANON = MAP_ANONYMOUS;
inline constexpr int MS_SYNC = 4;

/// Sets page permissions using the same contract as ART MemMap.
inline int mprotect(void* address, size_t length, int prot) {
    return art::WinArtProtect(address, length, prot) ? 0 : -1;
}

/// Applies supported memory advice through the Windows ART target.
inline int madvise(void* address, size_t length, int advice) {
    if (advice == MADV_DONTNEED) return art::WinArtDiscardPrivate(address, length) ? 0 : -1;
    if (advice == MADV_WILLNEED) return art::WinArtPrefetch(address, length) ? 0 : -1;
    errno = ENOTSUP;
    return -1;
}

/// Flushes a mapped file view for ART callers that request synchronous writeback.
inline int msync(void* address, size_t length, int flags) {
    if (flags == MS_SYNC && art::WinArtSyncFile(address, length)) return 0;
    errno = EINVAL;
    return -1;
}
