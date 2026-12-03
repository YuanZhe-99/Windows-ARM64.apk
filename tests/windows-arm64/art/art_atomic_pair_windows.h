#pragma once

#include <cstdint>
#include <intrin.h>

namespace art::windows {
/// Stores a native DexCache pointer and index as one aligned atomic pair.
template<class Pair>
class alignas(16) NativeDexCacheStorage {
public:
    /// Reads both 64-bit fields atomically using the Windows ARM64 interlocked ABI.
    Pair Load() {
        alignas(16) long long previous[2]{};
        _InterlockedCompareExchange128(words_, 0, 0, previous);
        Pair result;
        result.object = reinterpret_cast<decltype(result.object)>(static_cast<uintptr_t>(previous[0]));
        result.index = static_cast<size_t>(previous[1]);
        return result;
    }

    /// Publishes the pointer and index together using a lock-free compare/exchange loop.
    void Store(Pair value) {
        alignas(16) long long previous[2]{};
        const auto pointer = static_cast<long long>(reinterpret_cast<uintptr_t>(value.object));
        const auto index = static_cast<long long>(value.index);
        while (!_InterlockedCompareExchange128(words_, index, pointer, previous)) {}
    }

private:
    long long words_[2];
};
}
