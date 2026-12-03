#include <windows.h>
#include <psapi.h>
#include <cstdint>
#include <cstdio>
#include <string>

/// Runs the probe under the Windows debugger event API to observe noncontinuable fast-fail exceptions.
int wmain(int argc, wchar_t** argv) {
    if (argc < 2) return 2;
    std::wstring command;
    for (int i = 1; i < argc; ++i) {
        std::wstring arg(argv[i]);
        if (arg.find(L'"') != arg.npos || (!arg.empty() && arg.back() == L'\\')) return 2;
        command += L"\"" + arg + L"\" ";
    }
    STARTUPINFOW start{};
    start.cb = sizeof(start);
    PROCESS_INFORMATION process{};
    if (!CreateProcessW(argv[1], command.data(), nullptr, nullptr, TRUE, DEBUG_ONLY_THIS_PROCESS,
                        nullptr, nullptr, &start, &process)) return 2;
    CloseHandle(process.hThread);
    int result = 2;
    const ULONGLONG deadline = GetTickCount64() + 30'000;
    DEBUG_EVENT event{};
    while (GetTickCount64() < deadline && WaitForDebugEvent(&event, 1000)) {
        DWORD disposition = DBG_CONTINUE;
        if (event.dwDebugEventCode == CREATE_PROCESS_DEBUG_EVENT && event.u.CreateProcessInfo.hFile) {
            CloseHandle(event.u.CreateProcessInfo.hFile);
        } else if (event.dwDebugEventCode == LOAD_DLL_DEBUG_EVENT && event.u.LoadDll.hFile) {
            CloseHandle(event.u.LoadDll.hFile);
        } else if (event.dwDebugEventCode == EXCEPTION_DEBUG_EVENT) {
            const auto& record = event.u.Exception.ExceptionRecord;
            if (record.ExceptionCode != EXCEPTION_BREAKPOINT) {
                disposition = DBG_EXCEPTION_NOT_HANDLED;
                if (!event.u.Exception.dwFirstChance || record.ExceptionCode == 0xC0000409) {
                    MEMORY_BASIC_INFORMATION info{};
                    wchar_t image[32768]{};
                    VirtualQueryEx(process.hProcess, record.ExceptionAddress, &info, sizeof(info));
                    K32GetMappedFileNameW(process.hProcess, record.ExceptionAddress, image, ARRAYSIZE(image));
                    const auto rva = reinterpret_cast<uintptr_t>(record.ExceptionAddress) - reinterpret_cast<uintptr_t>(info.AllocationBase);
                    std::fprintf(stderr, "ART_DEBUG_EXCEPTION code=%08lx subcode=%llu rva=%zx image=%ls\n",
                        record.ExceptionCode, record.NumberParameters ? static_cast<unsigned long long>(record.ExceptionInformation[0]) : 0,
                        rva, image);
                }
            }
        } else if (event.dwDebugEventCode == EXIT_PROCESS_DEBUG_EVENT) {
            result = static_cast<int>(event.u.ExitProcess.dwExitCode);
            ContinueDebugEvent(event.dwProcessId, event.dwThreadId, disposition);
            break;
        }
        ContinueDebugEvent(event.dwProcessId, event.dwThreadId, disposition);
    }
    if (WaitForSingleObject(process.hProcess, 0) == WAIT_TIMEOUT) TerminateProcess(process.hProcess, 2);
    CloseHandle(process.hProcess);
    return result;
}
