#include "art_atomic_pair_windows.h"

#include <atomic>
#include <cstdio>
#include <thread>

namespace {
/// Models a native DexCache entry containing a pointer and an index.
struct Pair { int* object{}; size_t index{}; };
}

/// Stresses concurrent publication and rejects any mixed pointer/index pair.
int main() {
    art::windows::NativeDexCacheStorage<Pair> slot{};
    static_assert(sizeof(slot) == 16 && alignof(decltype(slot)) == 16);
    int first = 1;
    int second = 2;
    slot.Store({&first, 1});
    std::atomic<bool> failed{};
    auto work = [&](Pair pair) {
        for (unsigned i = 0; i < 40'000; ++i) {
            slot.Store(pair);
            const Pair value = slot.Load();
            if ((value.object != &first || value.index != 1) && (value.object != &second || value.index != 2)) {
                failed = true;
                break;
            }
        }
    };
    std::thread writer(work, Pair{&second, 2});
    work({&first, 1});
    writer.join();
    if (failed) return 1;
    std::puts("Windows ARM64 native DexCache pair PASS");
    return 0;
}
