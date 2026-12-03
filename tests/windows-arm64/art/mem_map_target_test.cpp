#include "base/mem_map.h"
#include "base/mman.h"

#include <windows.h>
#include <fcntl.h>
#include <io.h>
#include <share.h>
#include <cstdio>

namespace art {
/// Exercises the Windows target methods through ART's MemMap declarations.
class MemMapTest {
public:
    /// Checks anonymous memory plus an unaligned copy-on-write file view.
    static bool Run() {
        MemMap::TargetMMapInit();
        auto* region = static_cast<unsigned char*>(MemMap::TargetMMap(
            nullptr, 4096, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS, -1, 0));
        if (region == MAP_FAILED) return false;
        region[4095] = 72;
        bool passed = MemMap::TargetMUnmap(region, 2048) == -1 && region[4095] == 72;
        passed = MemMap::TargetMUnmap(region, 4096) == 0 && passed;
        if (!passed || MemMap::TargetMUnmap(region, 4096) != -1) return false;
        if (MemMap::TargetMMap(nullptr, 4096, PROT_EXEC, MAP_PRIVATE | MAP_ANONYMOUS, -1, 0) != MAP_FAILED) {
            return false;
        }

        wchar_t directory[MAX_PATH];
        wchar_t file[MAX_PATH];
        DWORD length = GetTempPathW(ARRAYSIZE(directory), directory);
        if (!length || length >= ARRAYSIZE(directory) || !GetTempFileNameW(directory, L"art", 0, file)) {
            return false;
        }
        int fd = -1;
        if (_wsopen_s(&fd, file, _O_RDWR | _O_BINARY | _O_TEMPORARY, _SH_DENYNO, 0) != 0) {
            DeleteFileW(file);
            return false;
        }
        passed = _write(fd, "0123456789", 10) == 10 && TestFile(fd);
        return _close(fd) == 0 && passed;
    }

private:
    /// Verifies offset normalization, private data and file-view cleanup.
    static bool TestFile(int fd) {
        auto* view = static_cast<char*>(MemMap::TargetMMap(nullptr, 5, PROT_READ | PROT_WRITE, MAP_PRIVATE, fd, 5));
        if (view == MAP_FAILED) return false;
        bool passed = view[0] == '5' && view[4] == '9';
        view[0] = 'X';
        char from_file{};
        passed = passed && _lseek(fd, 5, SEEK_SET) == 5 && _read(fd, &from_file, 1) == 1 && from_file == '5';
        return MemMap::TargetMUnmap(view, 5) == 0 && passed;
    }
};
}  // namespace art

/// Runs the target mapping tests as a standalone native PE executable.
int main() {
    if (!art::MemMapTest::Run()) return 1;
    std::puts("ART Windows MemMap target tests PASS");
    return 0;
}
