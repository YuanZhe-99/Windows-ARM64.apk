#pragma once

#include <windows.h>
#include <io.h>
#include <cerrno>

inline constexpr int LOCK_SH = 1;
inline constexpr int LOCK_EX = 2;
inline constexpr int LOCK_NB = 4;
inline constexpr int LOCK_UN = 8;

/// Locks the whole CRT file using the matching Windows shared or exclusive operation.
inline int flock(int fd, int action) {
    const int mode = action & ~LOCK_NB;
    if (fd < 0 || (mode != LOCK_SH && mode != LOCK_EX && action != LOCK_UN)) {
        errno = EINVAL;
        return -1;
    }
    const auto file = reinterpret_cast<HANDLE>(_get_osfhandle(fd));
    if (file == INVALID_HANDLE_VALUE) { errno = EBADF; return -1; }
    OVERLAPPED range{};
    DWORD flags = mode == LOCK_EX ? LOCKFILE_EXCLUSIVE_LOCK : 0;
    if (action & LOCK_NB) flags |= LOCKFILE_FAIL_IMMEDIATELY;
    const BOOL ok = action == LOCK_UN ? UnlockFileEx(file, 0, MAXDWORD, MAXDWORD, &range)
                                     : LockFileEx(file, flags, 0, MAXDWORD, MAXDWORD, &range);
    if (ok) return 0;
    errno = GetLastError() == ERROR_LOCK_VIOLATION ? EWOULDBLOCK : EIO;
    return -1;
}
