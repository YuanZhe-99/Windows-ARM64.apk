#pragma once

inline constexpr int RTLD_NOW = 2;
inline constexpr int RTLD_LAZY = 1;
inline constexpr int RTLD_LOCAL = 0;

/// Opens an explicitly named, absolute Windows host DLL.
void* dlopen(const char* path, int flags);
/// Resolves a PE export from a live library handle.
void* dlsym(void* handle, const char* name);
/// Releases a reference to a library opened by dlopen.
int dlclose(void* handle);
/// Returns and clears the last loader diagnostic for the calling thread.
char* dlerror();
