#include "sys/file.h"

#include <fcntl.h>
#include <share.h>
#include <cstdio>

/// Checks competing file handles, nonblocking error and release/reacquire behavior.
int main() {
    wchar_t directory[MAX_PATH];
    wchar_t path[MAX_PATH];
    const DWORD count = GetTempPathW(ARRAYSIZE(directory), directory);
    if (!count || count >= ARRAYSIZE(directory) || !GetTempFileNameW(directory, L"art", 0, path)) return 1;
    int first = -1;
    int second = -1;
    bool passed = _wsopen_s(&first, path, _O_RDWR | _O_BINARY, _SH_DENYNO, 0) == 0 &&
                  _wsopen_s(&second, path, _O_RDWR | _O_BINARY, _SH_DENYNO, 0) == 0;
    if (passed) {
        passed = flock(first, LOCK_EX) == 0 && flock(second, LOCK_EX | LOCK_NB) == -1 && errno == EWOULDBLOCK &&
                 flock(first, LOCK_UN) == 0 && flock(second, LOCK_EX | LOCK_NB) == 0 && flock(second, LOCK_UN) == 0;
    }
    if (first >= 0) _close(first);
    if (second >= 0) _close(second);
    if (!DeleteFileW(path) || !passed) return 1;
    std::puts("Windows ART file locking PASS");
    return 0;
}
