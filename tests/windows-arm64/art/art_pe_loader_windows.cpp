#include "dlfcn.h"

#include <windows.h>
#include <cstdio>
#include <cstring>
#include <string_view>

namespace {
thread_local char error[256];
thread_local bool error_pending;

/// Records an error until the caller consumes it with dlerror.
void Report(const char* operation, DWORD code) {
    std::snprintf(error, sizeof(error), "%s failed (Windows error %lu)", operation, code);
    error_pending = true;
}

/// Accepts only an absolute DOS path with an explicit DLL suffix.
bool DllPath(std::string_view path) {
    if (path.size() < 7 || path[1] != ':' || (path[2] != '\\' && path[2] != '/')) return false;
    const auto suffix = path.substr(path.size() - 4);
    return _strnicmp(suffix.data(), ".dll", 4) == 0;
}
}

void* dlopen(const char* path, int flags) {
    if ((flags != RTLD_NOW && flags != RTLD_LAZY) || !path || !DllPath(path)) {
        Report("host DLL path or flags", ERROR_INVALID_PARAMETER);
        return nullptr;
    }
    wchar_t wide[32768];
    if (!MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS, path, -1, wide, ARRAYSIZE(wide))) {
        Report("UTF-8 DLL path", GetLastError());
        return nullptr;
    }
    HMODULE module = LoadLibraryExW(wide, nullptr, LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR | LOAD_LIBRARY_SEARCH_SYSTEM32);
    if (!module) Report("LoadLibraryExW", GetLastError());
    return module;
}

void* dlsym(void* handle, const char* name) {
    if (!handle || !name || !*name) {
        Report("PE export argument", ERROR_INVALID_PARAMETER);
        return nullptr;
    }
    auto entry = GetProcAddress(static_cast<HMODULE>(handle), name);
    if (!entry) Report("GetProcAddress", GetLastError());
    return reinterpret_cast<void*>(entry);
}

int dlclose(void* handle) {
    if (!handle) {
        Report("PE library handle", ERROR_INVALID_HANDLE);
        return -1;
    }
    if (FreeLibrary(static_cast<HMODULE>(handle))) return 0;
    Report("FreeLibrary", GetLastError());
    return -1;
}

char* dlerror() {
    if (!error_pending) return nullptr;
    error_pending = false;
    return error;
}
