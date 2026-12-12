#include "nativeloader/native_loader.h"

#include "dlfcn.h"
#include "art_guest_callbacks.h"

#include <windows.h>
#include <cstdlib>
#include <cstring>
#include <filesystem>
#include <string>
#include <string_view>

ArtGuestLoad art_windows_guest_load = nullptr;
ArtGuestBind art_windows_guest_bind = nullptr;

/// Installs the product-owned guest callbacks before the VM starts.
extern "C" __declspec(dllexport) void winart_configure_guest(ArtGuestLoad load, ArtGuestBind bind) {
    art_windows_guest_load = load;
    art_windows_guest_bind = bind;
}

namespace {
/// Resolves ART's known bootstrap library names to adjacent native PE DLLs.
std::string BootstrapDll(std::string_view name) {
    static constexpr std::string_view libraries[]{"libicu_jni.so", "libjavacore.so", "libopenjdk.so",
                                                   "libopenjdkd.so", "libe0probe.so", "libjavacrypto.so"};
    bool recognized = false;
    for (const auto library : libraries) recognized |= name == library;
    const bool skiko = name == "libwinapk_skiko.so";
    if (!recognized && !skiko) return {};
    HMODULE module{};
    if (!GetModuleHandleExW(GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS | GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT,
                            reinterpret_cast<const wchar_t*>(&BootstrapDll), &module)) return {};
    wchar_t path[32768];
    const DWORD length = GetModuleFileNameW(module, path, ARRAYSIZE(path));
    if (!length || length >= ARRAYSIZE(path)) return {};
    const auto directory = std::filesystem::path(path).parent_path();
    if (skiko) {
#ifdef _M_X64
        constexpr auto file = "skiko-windows-x64.dll";
#else
        constexpr auto file = "skiko-windows-arm64.dll";
#endif
        const auto localSkia = directory / "skia" / file;
        std::error_code ec;
        if (std::filesystem::is_regular_file(localSkia, ec)) return localSkia.u8string();
        return (directory.parent_path() / "skia" / file).u8string();
    }
    std::string dll(name.substr(0, name.size() - 3));
    dll += ".dll";
    return (directory / dll).u8string();
}
}

namespace android {
/// Uses the process's bundled PE directory, which needs no linker namespace initialization.
void InitializeNativeLoader() {}

/// Keeps class-loader identity in ART's JNI registry for the process-local interpreter.
jstring CreateClassLoaderNamespace(JNIEnv*, int32_t, jobject, bool, jstring, jstring, jstring, jstring) {
    return nullptr;
}

/// Opens a bundled bootstrap DLL or an explicit absolute PE path.
void* OpenNativeLibrary(JNIEnv*, int32_t, const char* path, jobject, const char*, jstring,
                        bool* needs_native_bridge, char** error_msg) {
    *needs_native_bridge = false;
    *error_msg = nullptr;
    if (!path || !*path) {
        *error_msg = _strdup("Windows ART requires an explicit JNI library");
        return nullptr;
    }
    const auto bundled = BootstrapDll(path);
    if (bundled.empty() && std::string_view(path).find_first_of("/\\:") == std::string_view::npos) {
        *error_msg = _strdup("Windows ART only admits known bootstrap library names and absolute PE DLL paths");
        return nullptr;
    }
    void* library = dlopen(bundled.empty() ? path : bundled.c_str(), RTLD_NOW);
    if (!library) *error_msg = _strdup(dlerror());
    return library;
}

/// Releases PE module references owned by the ART JNI library registry.
bool CloseNativeLibrary(void* handle, bool needs_native_bridge, char** error_msg) {
    *error_msg = nullptr;
    if (!needs_native_bridge && dlclose(handle) == 0) return true;
    *error_msg = _strdup(needs_native_bridge ? "Windows ART has no guest native bridge" : dlerror());
    return false;
}

/// Releases the allocator-owned diagnostic from the loader.
void NativeLoaderFreeErrorMessage(char* message) { free(message); }

/// The PE loader carries no global linker namespace state to reset.
void ResetNativeLoader() {}
}
