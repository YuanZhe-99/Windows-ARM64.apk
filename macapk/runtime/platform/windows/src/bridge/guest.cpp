// guest.cpp -- process-private P4 APK namespace and host-owned guest JNI service.
#include "bridge.h"
#include "host_services.h"
#include "ndk_platform.h"
#include "surface.h"
#include "guest_graphics.h"
#include "guest_vulkan.h"
#include "../../../../guest/bionic/bionic_n2.h"
#include "../../../../guest/bionic/libraries.h"
#include "../../../../guest/jni/bridge.h"

#include <windows.h>
#include <atomic>
#include <cstdio>
#include <filesystem>
#include <memory>
#include <mutex>
#include <set>
#include <sstream>

namespace winapk::bridge {
namespace {

/// Retains the host-selected directories and profile without accepting app-supplied host paths.
struct GuestConfig {
    std::wstring libraries, helpers, android;
    std::string profile = "N2";
    std::set<std::string> admitted;
};
GuestConfig config;
std::mutex guestMutex;

/// Owns one app's providers, namespace, thread state and JNI bridge in teardown order.
struct GuestRuntime {
    std::unique_ptr<guest::BionicLibraries> support;
    std::unique_ptr<guest::N2BionicExtension> n2Support;
    std::unique_ptr<guest::ModuleSet> modules;
    std::unique_ptr<guest::ThreadRuntime> threads;
    std::unique_ptr<guest::JniBridge> jni;
    jobject loader = nullptr;
};
// Process lifetime: never run a JNI destructor after HotSpot or while Java workers remain.
GuestRuntime* runtime = nullptr;
std::atomic<jobject> artAppLoader{};
std::atomic<jobject> artFrameworkLoader{};

/// Retains the sole ART APK loader so bootstrap and Framework PE libraries stay in ART's host loader.
void SetArtAppLoader(JNIEnv* env, jclass, jobject loader) {
    if (!loader || artAppLoader.load()) return;
    jclass type = env->FindClass("java/lang/ClassLoader");
    const auto method = type ? env->GetMethodID(type, "getParent", "()Ljava/lang/ClassLoader;") : nullptr;
    if (!method) return;
    jobject parent = env->CallObjectMethod(loader, method);
    if (!parent || env->ExceptionCheck()) return;
    std::lock_guard lock(guestMutex);
    if (artAppLoader.load()) return;
    const auto framework = env->NewGlobalRef(parent);
    if (!framework) return;
    const auto app = env->NewGlobalRef(loader);
    if (!app) { env->DeleteGlobalRef(framework); return; }
    artFrameworkLoader.store(framework);
    artAppLoader.store(app);
}

/// Reports a stable loading category without clearing a hook's pending Java exception.
void Reject(JNIEnv* env, const guest::LoadError& error) {
    if (env->ExceptionCheck()) return;
    const std::string text = std::string(guest::CategoryName(error.category)) + ": " + error.reason;
    LogLine("[winapk] guest load rejected (" + error.where + "): " + text);
    jclass type = env->FindClass("java/lang/UnsatisfiedLinkError");
    if (type) { env->ThrowNew(type, text.c_str()); env->DeleteLocalRef(type); }
}

/// Creates the bridge once for the actual app loader, then initializes an explicit ELF root.
void Open(JNIEnv* env, jclass, jobject loader, jstring name) {
    try {
        const auto basename = Utf8(env, name);
        if (env->ExceptionCheck()) return;
        GuestRuntime* current;
        {
            std::lock_guard lock(guestMutex);
            if (config.libraries.empty() || !loader) {
                Reject(env, {guest::Category::AbiUnsupported, basename, "guest native is not configured"});
                return;
            }
            if (!config.admitted.contains(basename)) {
                Reject(env, {guest::Category::AbiUnsupported, basename, "library not present in APK arm64-v8a set"});
                return;
            }
            if (!runtime) {
                auto value = std::make_unique<GuestRuntime>();
                guest::LoadError error;
                const bool n0 = config.profile == "N0";
                const bool n2 = config.profile == "N2";
                std::vector<guest::HostSymbol> combinedImports;
                std::vector<guest::BuiltinLibrary> libraries;
                if (!n0) {
                    guest::ThreadRuntime::SetEnvLookup(&GuestEnvGet);
                    value->support = guest::BionicLibraries::Load(config.helpers + L"\\libwinapk-bionic.so", &error);
                    if (!value->support) { Reject(env, error); return; }
                    const auto baseImports = value->support->Imports();
                    combinedImports.assign(baseImports.begin(), baseImports.end());
                    const auto baseLibraries = value->support->Libraries();
                    libraries.assign(baseLibraries.begin(), baseLibraries.end());
                    if (n2) {
                        value->n2Support = guest::N2BionicExtension::Install(
                            config.helpers + L"\\libwinapk-bionic-n2.so",
                            config.android, libraries, combinedImports, &error);
                        if (!value->n2Support) { Reject(env, error); return; }
                        guest::BuiltinLibrary libandroid = NativeWindowLibrary();
                        AddNdkPlatformLibraries(libandroid, libraries);
                        libraries.push_back(std::move(libandroid));
                        AddGuestGraphicsLibraries(libraries);
                        if (!artAppLoader.load()) AddGuestVulkanLibrary(libraries);
                    }
                }
                value->modules = std::make_unique<guest::ModuleSet>(config.libraries, combinedImports, libraries, n2);
                if (n2) SetGuestVulkanModules(value->modules.get());
                value->threads = std::make_unique<guest::ThreadRuntime>(value->modules.get(), config.android);
                if (n2) value->threads->EnableN2AutoBind();
                value->jni = guest::JniBridge::Load(env, loader, *value->threads, *value->modules,
                    config.helpers + L"\\libwinapk-jni.so", &error, !n0, n2 ? 2048 : 64);
                if (!value->jni) { Reject(env, error); return; }
                value->loader = env->NewGlobalRef(loader);
                if (!value->loader) return;
                runtime = value.release();
            }
            current = runtime;
            if (!env->IsSameObject(loader, current->loader)) {
                Reject(env, {guest::Category::AbiUnsupported, basename, "additional guest ClassLoader is not admitted"});
                return;
            }
        }
        guest::LoadError error;
        if (!current->jni->OpenLibrary(env, basename, &error)) {
            Reject(env, error);
            return;
        }
        LogLine("[winapk] guest loaded " + basename);
    } catch (const std::bad_alloc&) {
        Reject(env, {guest::Category::HostMemory, "", "guest runtime allocation failed"});
    }
}

/// Binds native declarations only after an explicit root succeeded in this app namespace.
void BindExports(JNIEnv* env, jclass, jclass type) {
    GuestRuntime* current;
    { std::lock_guard lock(guestMutex); current = runtime; }
    if (!current || !current->jni->BindExports(env, type))
        Reject(env, {guest::Category::AbiUnsupported, "", "guest export binding failed"});
}

}  // namespace

bool RegisterGuest(JNIEnv* env) {
    JNINativeMethod methods[] = {
        {const_cast<char*>("openNative"), const_cast<char*>("(Ljava/lang/ClassLoader;Ljava/lang/String;)V"), reinterpret_cast<void*>(&Open)},
        {const_cast<char*>("bindNative"), const_cast<char*>("(Ljava/lang/Class;)V"), reinterpret_cast<void*>(&BindExports)},
        {const_cast<char*>("setArtAppLoader"), const_cast<char*>("(Ljava/lang/ClassLoader;)V"), reinterpret_cast<void*>(&SetArtAppLoader)},
    };
    return Bind(env, "com/macapk/loader/GuestNativeLoader", methods, static_cast<int>(std::size(methods)));
}

}  // namespace winapk::bridge

/// Routes a native library request from ART's designated APK loader to the existing guest service.
/// Returns: zero for another loader, one on success, negative with a diagnostic on failure.
extern "C" __declspec(dllexport) int winapk_bridge_art_load(JNIEnv* env, jobject loader, const char* path,
                                                           char* error, size_t errorSize) {
    using namespace winapk::bridge;
    const jobject owner = artAppLoader.load();
    if (!loader || !owner || env->IsSameObject(loader, artFrameworkLoader.load())) return 0;
    if (!env->IsSameObject(loader, owner)) {
        std::snprintf(error, errorSize, "GUEST_ABI_UNSUPPORTED: additional ART ClassLoader is not admitted");
        return -1;
    }
    const std::string request(path);
    const auto slash = request.find_last_of("/\\");
    const std::string name = request.substr(slash == std::string::npos ? 0 : slash + 1);
    if (config.libraries.empty()) {
        std::snprintf(error, errorSize, "GUEST_NATIVE_DISABLED: %s", name.c_str());
        return -1;
    }
    if (slash != std::string::npos) {
        try {
            const auto staged = std::filesystem::path(config.libraries) / std::filesystem::u8path(name);
            const auto expected = L"/" + staged.generic_wstring();
            const auto text = env->NewString(reinterpret_cast<const jchar*>(expected.data()),
                                             static_cast<jsize>(expected.size()));
            const char* encoded = text ? env->GetStringUTFChars(text, nullptr) : nullptr;
            const bool matches = encoded && request == encoded;
            if (encoded) env->ReleaseStringUTFChars(text, encoded);
            if (text) env->DeleteLocalRef(text);
            if (!matches) {
                if (env->ExceptionCheck()) env->ExceptionClear();
                std::snprintf(error, errorSize, "GUEST_ABI_UNSUPPORTED: library outside admitted APK directory");
                return -1;
            }
        } catch (const std::filesystem::filesystem_error&) {
            std::snprintf(error, errorSize, "GUEST_ABI_UNSUPPORTED: invalid guest library path");
            return -1;
        }
    }
    jstring id = env->NewStringUTF(name.c_str());
    if (id) { Open(env, nullptr, loader, id); env->DeleteLocalRef(id); }
    if (id && !env->ExceptionCheck()) return 1;
    auto exception = env->ExceptionOccurred();
    env->ExceptionClear();
    std::string message = "GUEST_ABI_UNSUPPORTED: ART guest library load failed";
    if (exception) {
        const jclass type = env->GetObjectClass(exception);
        const auto getMessage = type ? env->GetMethodID(type, "getMessage", "()Ljava/lang/String;") : nullptr;
        if (getMessage) {
            auto text = static_cast<jstring>(env->CallObjectMethod(exception, getMessage));
            if (text && !env->ExceptionCheck()) { message = Utf8(env, text); env->DeleteLocalRef(text); }
        }
        if (type) env->DeleteLocalRef(type);
        env->DeleteLocalRef(exception);
        if (env->ExceptionCheck()) env->ExceptionClear();
    }
    std::snprintf(error, errorSize, "%s", message.c_str());
    return -1;
}

/// Binds late native declarations in the ART app class through the existing ELF export resolver.
extern "C" __declspec(dllexport) void winapk_bridge_art_bind(JNIEnv* env, jobject loader, jclass type) {
    using namespace winapk::bridge;
    const jobject owner = artAppLoader.load();
    if (!loader || !owner || !env->IsSameObject(loader, owner)) return;
    GuestRuntime* current;
    { std::lock_guard lock(guestMutex); current = runtime; }
    if (current) current->jni->BindExports(env, type);
}

/// Configures the one APK namespace before its JVM starts, without running guest code.
extern "C" __declspec(dllexport) void winapk_bridge_configure_guest(
        const wchar_t* libraries, const wchar_t* helpers, const wchar_t* android,
        const char* admitted, const char* profile) {
    winapk::bridge::config = {libraries, helpers, android, profile && *profile ? profile : "N2"};
    std::istringstream names(admitted);
    for (std::string name; std::getline(names, name);) winapk::bridge::config.admitted.insert(name);
}
