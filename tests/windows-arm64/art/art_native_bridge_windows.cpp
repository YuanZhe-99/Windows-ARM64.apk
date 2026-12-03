#include "native_bridge_art_interface.h"

#include <nativebridge/native_bridge.h>
#include <cstdio>
#include <cstdlib>

namespace art {
namespace {
/// Terminates unexpected guest bridge transitions in the interpreter process.
[[noreturn]] void RejectBridge() {
    std::fputs("ART_WINDOWS_UNSUPPORTED_NATIVE_BRIDGE\n", stderr);
    std::abort();
}
}

/// Reports that host-only Windows ART did not load a guest bridge.
bool LoadNativeBridge(const std::string& library) {
    if (!library.empty()) std::fputs("Windows ART cannot load a guest native bridge\n", stderr);
    return false;
}

/// Refuses Android pre-fork guest bridge setup.
void PreInitializeNativeBridge(const std::string&) { RejectBridge(); }
/// Refuses an Android zygote fork transition.
void PreZygoteForkNativeBridge() { RejectBridge(); }
/// Refuses guest bridge startup.
void InitializeNativeBridge(JNIEnv*, const char*) { RejectBridge(); }
/// Releases the absent guest bridge at ordinary runtime teardown.
void UnloadNativeBridge() {}
}

namespace android {
/// Reports no guest trampoline in the Windows PE process.
void* NativeBridgeGetTrampoline(void*, const char*, const char*, uint32_t) { return nullptr; }
}
