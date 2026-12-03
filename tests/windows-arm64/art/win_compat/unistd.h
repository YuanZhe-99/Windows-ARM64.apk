#pragma once

#ifndef _WIN32
#error This compatibility header is for the Windows ART build.
#endif

#define STDIN_FILENO 0
#define STDOUT_FILENO 1
#define STDERR_FILENO 2

#ifndef __cplusplus
#include <io.h>
#include <BaseTsd.h>
#include <stdint.h>
#include <sys/cdefs.h>
typedef SSIZE_T ssize_t;
typedef unsigned int useconds_t;
#ifndef W_OK
#define W_OK 2
#endif
#else
#include <cerrno>
#include <io.h>
#include <chrono>
#include <thread>
#include <windows.h>
#undef PURE
#undef ERROR
#undef CONST
#undef interface

using ssize_t = SSIZE_T;
using mode_t = uint32_t;
using off64_t = int64_t;
using pid_t = int;
using uint = unsigned int;
using useconds_t = unsigned int;

inline constexpr int W_OK = 2;

inline constexpr int _SC_PAGESIZE = 1;
inline constexpr int _SC_PAGE_SIZE = _SC_PAGESIZE;
inline constexpr int _SC_NPROCESSORS_CONF = 2;

/// Returns Windows page size for the only sysconf selector used by MemMap.
inline long sysconf(int name) {
    if (name == _SC_NPROCESSORS_CONF) return static_cast<long>(GetActiveProcessorCount(ALL_PROCESSOR_GROUPS));
    if (name != _SC_PAGESIZE) {
        errno = EINVAL;
        return -1;
    }
    SYSTEM_INFO info{};
    GetNativeSystemInfo(&info);
    return static_cast<long>(info.dwPageSize);
}

/// Resizes a Windows CRT file without narrowing the ART offset.
inline int ftruncate(int fd, int64_t length) {
    const errno_t status = _chsize_s(fd, length);
    if (!status) return 0;
    errno = status;
    return -1;
}

/// Sleeps for the relative interval needed by ART's native diagnostics and waits.
inline int usleep(unsigned int usec) {
    std::this_thread::sleep_for(std::chrono::microseconds(usec));
    return 0;
}

/// Sleeps for an ART host timeout in whole seconds.
inline unsigned int sleep(unsigned int seconds) {
    std::this_thread::sleep_for(std::chrono::seconds(seconds));
    return 0;
}

// The ART source expects the bionic/glibc retry idiom. clang-cl supports statement expressions.
#ifndef TEMP_FAILURE_RETRY
#define TEMP_FAILURE_RETRY(expression)                                        \
    ({ decltype(expression) result;                                          \
       do { result = (expression); } while (result == -1 && errno == EINTR); \
       result; })
#endif
#endif  // __cplusplus
