#pragma once

#include <stdint.h>
#include <string.h>

// The two POSIX types appearing in the r84 ZipArchive API on Windows.
typedef int64_t off64_t;
typedef uint32_t mode_t;

/// Formats a CRT error with the POSIX integer-returning strerror_r contract.
static inline int strerror_r(int error, char* buffer, size_t size) { return strerror_s(buffer, size, error); }

#ifdef __cplusplus
#define __BEGIN_DECLS extern "C" {
#define __END_DECLS }
#else
#define __BEGIN_DECLS
#define __END_DECLS
#endif
