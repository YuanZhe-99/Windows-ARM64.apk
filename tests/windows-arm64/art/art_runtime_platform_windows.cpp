#include "base/utils.h"
#include "native_stack_dump.h"
#include "thread.h"

#include <windows.h>
#include <tlhelp32.h>
#include <limits>
#include <ostream>

namespace art {
/// Uses Windows' own guard page and explicit interpreter stack checks.
void Thread::SetUpAlternateSignalStack() {}

/// Completes thread teardown without touching the Windows stack guard.
void Thread::TearDownAlternateSignalStack() {}

/// The explicit stack-check path has no alternate signal stack to discard.
void Thread::MadviseAwayAlternateSignalStack() {}

/// Emits a native stack for the calling thread without suspending arbitrary host threads.
void DumpNativeStack(std::ostream& out, pid_t tid, BacktraceMap*, const char* prefix,
                     ArtMethod*, void*, bool skip_frames) {
    if (static_cast<uint32_t>(tid) != GetCurrentThreadId()) {
        out << prefix << "Windows native stack unavailable for another thread\n";
        return;
    }
    void* frames[64];
    const USHORT count = CaptureStackBackTrace(skip_frames ? 1 : 0, ARRAYSIZE(frames), frames, nullptr);
    for (USHORT i = 0; i < count; ++i) out << prefix << '#' << i << " pc " << frames[i] << '\n';
}

/// Sets the current Windows thread description from the ART UTF-8 name.
void SetWindowsThreadName(const char* name) {
    wchar_t buffer[256];
    if (name && MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS, name, -1, buffer, ARRAYSIZE(buffer))) {
        SetThreadDescription(GetCurrentThread(), buffer);
    }
}

/// Obtains a Windows thread description when that thread is still present.
std::string WindowsThreadName(pid_t tid) {
    HANDLE handle = OpenThread(THREAD_QUERY_LIMITED_INFORMATION, FALSE, static_cast<DWORD>(tid));
    if (!handle) return {};
    wchar_t* description = nullptr;
    HRESULT status = GetThreadDescription(handle, &description);
    CloseHandle(handle);
    if (FAILED(status) || !description) return {};
    const int count = WideCharToMultiByte(CP_UTF8, WC_ERR_INVALID_CHARS, description, -1, nullptr, 0, nullptr, nullptr);
    std::string result;
    if (count > 1) {
        result.resize(static_cast<size_t>(count));
        if (WideCharToMultiByte(CP_UTF8, WC_ERR_INVALID_CHARS, description, -1, result.data(), count, nullptr, nullptr)) {
            result.pop_back();
        } else {
            result.clear();
        }
    }
    LocalFree(description);
    return result;
}

/// Returns the current number of live threads owned by the ART process.
int WindowsTaskCount() {
    HANDLE snapshot = CreateToolhelp32Snapshot(TH32CS_SNAPTHREAD, 0);
    if (snapshot == INVALID_HANDLE_VALUE) return -1;
    THREADENTRY32 item{};
    item.dwSize = sizeof(item);
    int result = -1;
    if (Thread32First(snapshot, &item)) {
        result = 0;
        do {
            if (item.th32OwnerProcessID == GetCurrentProcessId()) ++result;
        } while (Thread32Next(snapshot, &item));
    }
    CloseHandle(snapshot);
    return result;
}
}
