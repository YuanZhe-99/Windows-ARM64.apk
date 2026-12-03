#pragma once

#include "byteswap.h"

/// Encodes a 16-bit little-endian host value in big-endian form.
inline uint16_t htobe16(uint16_t value) { return bswap_16(value); }
/// Encodes a 32-bit little-endian host value in big-endian form.
inline uint32_t htobe32(uint32_t value) { return bswap_32(value); }
/// Encodes a 64-bit little-endian host value in big-endian form.
inline uint64_t htobe64(uint64_t value) { return bswap_64(value); }
