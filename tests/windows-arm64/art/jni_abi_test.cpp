#include <windows.h>
#include <jni.h>
#include <cstdio>
#include <cstring>

#include "art_jni_call_windows.h"

#if !defined(_M_ARM64) || defined(_M_ARM64EC)
#error Build this test for native Windows ARM64.
#endif

namespace {
using namespace art::windows;

/// Preserves the bits of a floating-point argument without a numeric conversion.
template<class T>
uint64_t Bits(T value) {
    uint64_t bits{};
    std::memcpy(&bits, &value, sizeof(value));
    return bits;
}

/// Checks shorty packing through the handwritten register and stack call path.
bool TestPackedCalls(HMODULE module) {
    auto mixed = reinterpret_cast<void (*)()>(GetProcAddress(module, "ArtAbiMixed"));
    auto floating = reinterpret_cast<void (*)()>(GetProcAddress(module, "ArtAbiFloat"));
    auto critical = reinterpret_cast<void (*)()>(GetProcAddress(module, "ArtAbiCritical"));
    const uint64_t args[]{Bits(-1), Bits(0.125), Bits(-2), Bits(0.25f), Bits(-3), Bits(0.5),
        0xFEED, Bits(1.0f), 0x123456789ABLL, Bits(2.0), JNI_TRUE, Bits(4.0f), Bits(-7),
        Bits(8.0), Bits(-0x23456789ABCLL), Bits(16.0f), Bits(-9), Bits(32.0)};
    ArtNativeCall call;
    ArtNativeResult result{};
    if (PackArtNativeCall("JIV", 0, 0, args, &call)) return false;
    if (!PackArtNativeCall("JIDBFSDCFJDZFIDJFID", 0, 0, args, &call) ||
        call.slots != 4 || !ArtCallWindows(mixed, &call, &result) || result.integer != 0x76543210FEDCBALL) {
        std::fputs("packed mixed native call failed\n", stderr);
        return false;
    }
    const uint64_t fp_args[]{Bits(1.5f), Bits(2.0)};
    if (!PackArtNativeCall("DFD", 0, 0, fp_args, &call) ||
        !ArtCallWindows(floating, &call, &result) || result.floating != Bits(3.0)) return false;
    const uint64_t critical_args[]{Bits(-7), Bits(2.5), 0x123456789ABLL};
    return !PackArtNativeCall("JL", 0, 0, critical_args, &call, true) &&
        PackArtNativeCall("JIDJ", 111, 222, critical_args, &call, true) &&
        ArtCallWindows(critical, &call, &result) && result.integer == critical_args[2];
}

/// Checks that Windows unwinds from the dynamically loaded DLL through the assembly frame.
bool TestUnwind(HMODULE module) {
    auto capture = reinterpret_cast<void (*)()>(GetProcAddress(module, "ArtAbiCapture"));
    void* frames[16]{};
    const uint64_t capture_args[]{reinterpret_cast<uintptr_t>(frames), ARRAYSIZE(frames)};
    ArtNativeCall call;
    ArtNativeResult result{};
    if (!PackArtNativeCall("IJI", 0, 0, capture_args, &call) || !ArtCallWindows(capture, &call, &result)) {
        return false;
    }
    DWORD64 base{};
    const auto entry = RtlLookupFunctionEntry(reinterpret_cast<uintptr_t>(&ArtCallWindows), &base, nullptr);
    if (!entry || result.integer > ARRAYSIZE(frames)) return false;
    for (size_t i = 0; i + 1 < result.integer; ++i) {
        if (RtlLookupFunctionEntry(reinterpret_cast<uintptr_t>(frames[i]), &base, nullptr) == entry) return true;
    }
    std::fprintf(stderr, "Windows stack walk stopped after %llu frames (caller=%p)\n",
                 static_cast<unsigned long long>(result.integer), reinterpret_cast<void*>(&ArtCallWindows));
    for (size_t i = 0; i < result.integer; ++i) std::fprintf(stderr, "  %p\n", frames[i]);
    return false;
}

/// Verifies that SEH dispatch can find a handler above the assembly frame.
bool TestExceptionDispatch(HMODULE module) {
    auto raise = reinterpret_cast<void (*)()>(GetProcAddress(module, "ArtAbiRaise"));
    ArtNativeCall call;
    ArtNativeResult result{};
    if (!raise || !PackArtNativeCall("V", 0, 0, nullptr, &call)) return false;
    __try {
        ArtCallWindows(raise, &call, &result);
    } __except (GetExceptionCode() == 0xE0415254 ? EXCEPTION_EXECUTE_HANDLER : EXCEPTION_CONTINUE_SEARCH) {
        return true;
    }
    return false;
}
}  // namespace

/// Loads a PE fixture by absolute path and checks a typed Windows JNI call.
int wmain(int argc, wchar_t** argv) {
    if (argc != 2) return 2;
    PROCESS_MITIGATION_CONTROL_FLOW_GUARD_POLICY cfg{};
    if (!GetProcessMitigationPolicy(GetCurrentProcess(), ProcessControlFlowGuardPolicy, &cfg, sizeof(cfg)) ||
        !cfg.EnableControlFlowGuard) {
        std::fputs("Control Flow Guard was not enabled in the test process\n", stderr);
        return 1;
    }
    wchar_t path[32768];
    DWORD length = GetFullPathNameW(argv[1], ARRAYSIZE(path), path, nullptr);
    if (!length || length >= ARRAYSIZE(path)) return 2;
    HMODULE module = LoadLibraryExW(path, nullptr, LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR |
                                                  LOAD_LIBRARY_SEARCH_SYSTEM32);
    if (!module) {
        std::fprintf(stderr, "LoadLibraryExW failed (%lu)\n", GetLastError());
        return 1;
    }
    using Mixed = jlong (JNICALL*)(JNIEnv*, jclass,
        jint, jdouble, jbyte, jfloat, jshort, jdouble, jchar, jfloat, jlong, jdouble,
        jboolean, jfloat, jint, jdouble, jlong, jfloat, jint, jdouble);
    auto mixed = reinterpret_cast<Mixed>(GetProcAddress(module, "ArtAbiMixed"));
    bool passed = mixed && mixed(nullptr, nullptr, -1, 0.125, -2, 0.25f, -3, 0.5, 0xFEED, 1.0f,
        0x123456789ABLL, 2.0, JNI_TRUE, 4.0f, -7, 8.0, -0x23456789ABCLL, 16.0f, -9, 32.0) ==
        0x76543210FEDCBALL;
    passed = passed && TestPackedCalls(module) && TestUnwind(module) && TestExceptionDispatch(module);
    if (!FreeLibrary(module) || !passed) return 1;
    std::puts("Windows ARM64 PE mixed JNI call PASS");
    return 0;
}
