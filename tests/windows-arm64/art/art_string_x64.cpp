#include <cstdint>
#include <cstring>
#include "asm_defines.h"

/// Compares exactly count UTF-16 units without reading beyond the final unit.
extern "C" int __memcmp16(const uint16_t* a, const uint16_t* b, size_t count) {
    for (size_t i = 0; i < count; ++i) {
        if (a[i] != b[i]) return a[i] - b[i];
    }
    return 0;
}

/// Searches the compressed or wide r84 string payload using its encoded count.
extern "C" int art_quick_indexof(const void* object, uint32_t ch, int start) {
    static_assert(STRING_COMPRESSION_FEATURE == 1);
    const auto* bytes = static_cast<const uint8_t*>(object);
    uint32_t count;
    std::memcpy(&count, bytes + MIRROR_STRING_COUNT_OFFSET, sizeof(count));
    const auto* data = bytes + MIRROR_STRING_VALUE_OFFSET;
    for (int i = start < 0 ? 0 : start; i < static_cast<int>(count >> 1); ++i) {
        uint16_t value;
        if (count & 1) std::memcpy(&value, data + 2 * size_t(i), sizeof(value));
        else value = data[i];
        if (value == ch) return i;
    }
    return -1;
}
