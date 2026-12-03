#include "dlfcn.h"
#include "nativeloader/native_loader.h"

#include <windows.h>
#include <cstdio>

/// Verifies PE loading, export lookup and one-shot failure diagnostics.
int wmain(int argc, wchar_t** argv) {
    if (argc != 2 && argc != 3) return 2;
    if (dlopen("art_jni_abi_fixture.dll", RTLD_NOW) || !dlerror() || dlerror()) return 1;
    char utf8[32768];
    if (!WideCharToMultiByte(CP_UTF8, WC_ERR_INVALID_CHARS, argv[1], -1, utf8, ARRAYSIZE(utf8), nullptr, nullptr)) return 1;
    bool bridged = true;
    char* error = nullptr;
    void* library = android::OpenNativeLibrary(nullptr, 33, utf8, nullptr, nullptr, nullptr, &bridged, &error);
    if (!library) {
        std::fprintf(stderr, "%s\n", error);
        android::NativeLoaderFreeErrorMessage(error);
        return 1;
    }
    const bool passed = !bridged && !error && dlsym(library, "ArtAbiFloat") && !dlerror() &&
        !dlsym(library, "ArtAbiNonexistent") && dlerror() && !dlerror();
    if (!android::CloseNativeLibrary(library, false, &error)) {
        android::NativeLoaderFreeErrorMessage(error);
        return 1;
    }
    if (!passed) return 1;
    if (android::OpenNativeLibrary(nullptr, 33, "libguest.so", nullptr, nullptr, nullptr, &bridged, &error) ||
        bridged || !error) return 1;
    android::NativeLoaderFreeErrorMessage(error);
    if (argc == 3) {
        library = android::OpenNativeLibrary(nullptr, 33, "libicu_jni.so", nullptr, nullptr, nullptr, &bridged, &error);
        if (!library || bridged || error) {
            android::NativeLoaderFreeErrorMessage(error);
            return 1;
        }
        using OnLoad = jint (JNICALL*)(JavaVM*, void*);
        auto load = reinterpret_cast<OnLoad>(dlsym(library, "JNI_OnLoad"));
        const bool refused = load && load(nullptr, nullptr) == JNI_ERR;
        if (!android::CloseNativeLibrary(library, false, &error) || !refused) {
            android::NativeLoaderFreeErrorMessage(error);
            return 1;
        }
    }
    std::puts("ART Windows PE library loading PASS");
    return 0;
}
