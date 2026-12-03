#include "palette/palette.h"

#include <windows.h>
#include <algorithm>
#include <cerrno>
#include <cstdio>

namespace {
constexpr int priorities[]{THREAD_PRIORITY_LOWEST, THREAD_PRIORITY_BELOW_NORMAL, THREAD_PRIORITY_NORMAL,
                           THREAD_PRIORITY_ABOVE_NORMAL, THREAD_PRIORITY_HIGHEST};

/// Opens a thread only if it belongs to the ART process.
HANDLE OpenArtThread(int32_t id, DWORD access) {
    if (id <= 0) return nullptr;
    HANDLE thread = OpenThread(access | THREAD_QUERY_LIMITED_INFORMATION, FALSE, static_cast<DWORD>(id));
    if (thread && GetProcessIdOfThread(thread) != GetCurrentProcessId()) {
        CloseHandle(thread);
        return nullptr;
    }
    return thread;
}

/// Returns the Palette status corresponding to a Windows scheduling failure.
palette_status_t Fail() { errno = EACCES; return PALETTE_STATUS_CHECK_ERRNO; }
}

/// Sets the nearest native Windows priority for the Java priority band.
palette_status_t PaletteSchedSetPriority(int32_t id, int32_t priority) {
    if (priority < 1 || priority > 10) return PALETTE_STATUS_INVALID_ARGUMENT;
    HANDLE thread = OpenArtThread(id, THREAD_SET_LIMITED_INFORMATION);
    if (!thread) return Fail();
    BOOL changed = SetThreadPriority(thread, priorities[(priority - 1) / 2]);
    CloseHandle(thread);
    return changed ? PALETTE_STATUS_OK : Fail();
}

/// Returns a representative Java priority derived from the live host thread.
palette_status_t PaletteSchedGetPriority(int32_t id, int32_t* priority) {
    if (!priority) return PALETTE_STATUS_INVALID_ARGUMENT;
    HANDLE thread = OpenArtThread(id, 0);
    if (!thread) return Fail();
    int actual = GetThreadPriority(thread);
    CloseHandle(thread);
    if (actual == THREAD_PRIORITY_ERROR_RETURN) return Fail();
    *priority = 5 + 2 * std::clamp(actual, THREAD_PRIORITY_LOWEST, THREAD_PRIORITY_HIGHEST);
    return PALETTE_STATUS_OK;
}

/// Records a diagnostic stack supplied by ART's normal reporting path.
palette_status_t PaletteWriteCrashThreadStacks(const char* stack, size_t length) {
    if (!stack) return PALETTE_STATUS_INVALID_ARGUMENT;
    return std::fwrite(stack, 1, length, stderr) == length ? PALETTE_STATUS_OK : Fail();
}

/// Reports that no Android trace collector is enabled in the process.
palette_status_t PaletteTraceEnabled(bool* enabled) { *enabled = false; return PALETTE_STATUS_OK; }
/// Refuses an Android trace begin on Windows.
palette_status_t PaletteTraceBegin(const char*) { return PALETTE_STATUS_NOT_SUPPORTED; }
/// Refuses an Android trace end on Windows.
palette_status_t PaletteTraceEnd() { return PALETTE_STATUS_NOT_SUPPORTED; }
/// Refuses an Android trace counter on Windows.
palette_status_t PaletteTraceIntegerValue(const char*, int32_t) { return PALETTE_STATUS_NOT_SUPPORTED; }
/// Reports that Android ashmem allocation is unavailable.
palette_status_t PaletteAshmemCreateRegion(const char*, size_t, int* fd) { *fd = -1; return PALETTE_STATUS_NOT_SUPPORTED; }
/// Reports that Android ashmem protection is unavailable.
palette_status_t PaletteAshmemSetProtRegion(int, int) { return PALETTE_STATUS_NOT_SUPPORTED; }
/// Refuses Android boot-image staging in the interpreter runtime.
palette_status_t PaletteCreateOdrefreshStagingDirectory(const char** path) { *path = nullptr; return PALETTE_STATUS_NOT_SUPPORTED; }
/// Reports that the interpreter process emits no dex2oat events.
palette_status_t PaletteShouldReportDex2oatCompilation(bool* value) { *value = false; return PALETTE_STATUS_OK; }
/// Declines a dex2oat start notification.
palette_status_t PaletteNotifyStartDex2oatCompilation(int, int, int, int) { return PALETTE_STATUS_NOT_SUPPORTED; }
/// Declines a dex2oat finish notification.
palette_status_t PaletteNotifyEndDex2oatCompilation(int, int, int, int) { return PALETTE_STATUS_NOT_SUPPORTED; }
/// Declines Android-specific DEX load telemetry.
palette_status_t PaletteNotifyDexFileLoaded(const char*) { return PALETTE_STATUS_NOT_SUPPORTED; }
/// Declines Android-specific OAT load telemetry.
palette_status_t PaletteNotifyOatFileLoaded(const char*) { return PALETTE_STATUS_NOT_SUPPORTED; }
/// Reports that there is no Android JNI event provider on this host.
palette_status_t PaletteShouldReportJniInvocations(bool* value) { *value = false; return PALETTE_STATUS_OK; }
/// Declines Android JNI entry telemetry.
palette_status_t PaletteNotifyBeginJniInvocation(JNIEnv*) { return PALETTE_STATUS_NOT_SUPPORTED; }
/// Declines Android JNI exit telemetry.
palette_status_t PaletteNotifyEndJniInvocation(JNIEnv*) { return PALETTE_STATUS_NOT_SUPPORTED; }
/// Declines Android lock telemetry on Windows.
palette_status_t PaletteReportLockContention(JNIEnv*, int32_t, const char*, int32_t, const char*,
                                             const char*, int32_t, const char*, const char*, const char*) {
    return PALETTE_STATUS_NOT_SUPPORTED;
}
