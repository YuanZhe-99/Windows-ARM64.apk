#pragma once

#include <cstddef>

namespace art {
/// Applies ART interpreter page protections to a Windows-owned range.
bool WinArtProtect(void* address, size_t length, int prot);
/// Zeroes anonymous private pages without changing permissions or ownership.
bool WinArtDiscardPrivate(void* address, size_t length);
/// Requests asynchronous prefetch for a mapped range.
bool WinArtPrefetch(void* address, size_t length);
/// Flushes mapped-file pages without taking ownership of the mapping.
bool WinArtSyncFile(void* address, size_t length);
}
