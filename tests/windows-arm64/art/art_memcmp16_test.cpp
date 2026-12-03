#include <windows.h>

#include <algorithm>
#include <array>
#include <cstdint>
#include <cstdio>
#include <cstring>

extern "C" int __memcmp16(const uint16_t*, const uint16_t*, size_t);
#ifdef ART_TEST_INDEXOF
#include "asm_defines.h"
extern "C" int art_quick_indexof(const void*, uint32_t, int);
#endif

namespace {
/// Checks both source alignments, matching data and first-difference semantics.
bool CompareOffsets() {
    alignas(16) std::array<uint16_t, 40> first{};
    alignas(16) std::array<uint16_t, 40> second{};
    for (size_t a = 0; a < 8; ++a) {
        for (size_t b = 0; b < 8; ++b) {
            for (size_t n = 0; n <= 24; ++n) {
                for (size_t i = 0; i < n; ++i) first[a + i] = second[b + i] = static_cast<uint16_t>(i * 3109);
                if (__memcmp16(first.data() + a, second.data() + b, n) != 0) return false;
                if (n) {
                    size_t index = n / 2;
                    first[a + index] = 17;
                    second[b + index] = 900;
                    if (__memcmp16(first.data() + a, second.data() + b, n) != -883 ||
                        __memcmp16(second.data() + b, first.data() + a, n) != 883) return false;
                }
            }
        }
    }
    return true;
}

/// Compares ranges ending at an inaccessible page without accessing the guard.
bool CompareAtBoundary() {
    SYSTEM_INFO info{};
    GetNativeSystemInfo(&info);
    const size_t page = info.dwPageSize;
    auto* memory = static_cast<unsigned char*>(VirtualAlloc(nullptr, page * 4, MEM_RESERVE, PAGE_NOACCESS));
    if (!memory) return false;
    bool passed = VirtualAlloc(memory, page, MEM_COMMIT, PAGE_READWRITE) &&
                  VirtualAlloc(memory + page * 2, page, MEM_COMMIT, PAGE_READWRITE);
    if (passed) {
        auto* left = reinterpret_cast<uint16_t*>(memory + page) - 7;
        auto* right = reinterpret_cast<uint16_t*>(memory + page * 3) - 7;
        std::fill_n(left, 7, uint16_t{0xD7FF});
        std::fill_n(right, 7, uint16_t{0xD7FF});
        passed = __memcmp16(left, right, 7) == 0;
        right[6] = 0xD800;
        passed = passed && __memcmp16(left, right, 7) == -1;
    }
    return VirtualFree(memory, 0, MEM_RELEASE) && passed;
}

#ifdef ART_TEST_INDEXOF
/// Checks compressed and UTF-16 search paths with the generated Windows string offsets.
bool CheckIndexOf() {
    static_assert(STRING_COMPRESSION_FEATURE == 1);
    alignas(16) uint8_t object[64]{};
    constexpr uint8_t bytes[]{'x', 'a', 'b', 'a', 'c', 'a'};
    uint32_t count = static_cast<uint32_t>(sizeof(bytes) << 1);
    std::memcpy(object + MIRROR_STRING_COUNT_OFFSET, &count, sizeof(count));
    std::memcpy(object + MIRROR_STRING_VALUE_OFFSET, bytes, sizeof(bytes));
    if (art_quick_indexof(object, 'a', -5) != 1 || art_quick_indexof(object, 'a', 2) != 3 ||
        art_quick_indexof(object, 'a', 6) != -1 || art_quick_indexof(object, 0x03BB, 0) != -1) return false;
    constexpr uint16_t wide[]{'x', 0x03BB, 'b', 0x03BB, 'c', 0x03BB};
    count = static_cast<uint32_t>((std::size(wide) << 1) | 1);
    std::memcpy(object + MIRROR_STRING_COUNT_OFFSET, &count, sizeof(count));
    std::memcpy(object + MIRROR_STRING_VALUE_OFFSET, wide, sizeof(wide));
    return art_quick_indexof(object, 0x03BB, 0) == 1 && art_quick_indexof(object, 0x03BB, 4) == 5 &&
           art_quick_indexof(object, 0x03BB, 8) == -1;
}
#endif
}

/// Exercises the original r84 ARM64 leaf through the Windows ABI.
int main() {
    if (!CompareOffsets() || !CompareAtBoundary()) return 1;
#ifdef ART_TEST_INDEXOF
    if (!CheckIndexOf()) return 1;
#endif
    std::puts("r84 ARM64 __memcmp16 leaf PASS");
    return 0;
}
