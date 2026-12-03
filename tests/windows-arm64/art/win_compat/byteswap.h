#pragma once

#include <cstdint>

/// Reverses the bytes of one 16-bit Android data word.
inline uint16_t bswap_16(uint16_t value) { return __builtin_bswap16(value); }
/// Reverses the bytes of one 32-bit Android data word.
inline uint32_t bswap_32(uint32_t value) { return __builtin_bswap32(value); }
/// Reverses the bytes of one 64-bit Android data word.
inline uint64_t bswap_64(uint64_t value) { return __builtin_bswap64(value); }
