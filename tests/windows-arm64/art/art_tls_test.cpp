#include "art_tls_windows.h"

#include <atomic>
#include <cerrno>
#include <cstdio>
#include <thread>

namespace {
std::atomic<unsigned> destroyed{};

/// Records the value delivered by Windows on thread exit.
void CALLBACK OnThreadExit(void* value) {
    destroyed.fetch_or(*static_cast<unsigned*>(value));
}
}

/// Checks per-thread values, teardown, explicit detach and last-error preservation.
int main() {
    using namespace art::windows;
    ThreadSlot slot;
    if (CreateThreadSlot(&slot, OnThreadExit) != 0 || CreateThreadSlot(&slot, OnThreadExit) != EINVAL) return 1;
    unsigned main_value = 1;
    unsigned worker = 2;
    unsigned detached = 4;
    if (SetThreadSlot(slot, &main_value) != 0) return 1;
    std::atomic<bool> failed{};
    auto perform = [&](unsigned* value, bool detach) {
        if (GetThreadSlot(slot) || SetThreadSlot(slot, value) != 0) failed = true;
        SetLastError(ERROR_BUSY);
        if (GetThreadSlot(slot) != value || GetLastError() != ERROR_BUSY) failed = true;
        if (detach && SetThreadSlot(slot, nullptr) != 0) failed = true;
    };
    std::thread first(perform, &worker, false);
    std::thread second(perform, &detached, true);
    first.join();
    second.join();
    if (failed || destroyed != 2 || GetThreadSlot(slot) != &main_value ||
        SetThreadSlot(slot, nullptr) != 0 || DeleteThreadSlot(&slot) != 0 ||
        SetThreadSlot(slot, &main_value) != EINVAL || destroyed != 2) return 1;
    std::puts("ART Windows thread slot PASS");
    return 0;
}
