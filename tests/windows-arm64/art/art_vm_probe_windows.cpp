#include "dlfcn.h"

#include <jni.h>
#include <windows.h>
#include <tlhelp32.h>

#include <cstdio>
#include <filesystem>
#include <string>
#include <vector>

namespace {
/// Reports the CRT invalid-parameter site and preserves its normal fast-fail behavior.
void InvalidParameter(const wchar_t* expression, const wchar_t* function, const wchar_t* file,
                      unsigned line, uintptr_t) {
    std::fprintf(stderr, "ART_CRT_INVALID_PARAMETER %ls %ls %ls:%u\n", expression ? expression : L"?",
                 function ? function : L"?", file ? file : L"?", line);
    void* pcs[32]{};
    const auto count = CaptureStackBackTrace(0, ARRAYSIZE(pcs), pcs, nullptr);
    for (USHORT i = 0; i < count; ++i) {
        MEMORY_BASIC_INFORMATION info{};
        if (VirtualQuery(pcs[i], &info, sizeof(info))) {
            wchar_t image[MAX_PATH]{};
            GetModuleFileNameW(static_cast<HMODULE>(info.AllocationBase), image, ARRAYSIZE(image));
            std::fprintf(stderr, "ART_CRT_FRAME %zx %ls\n", reinterpret_cast<uintptr_t>(pcs[i]) -
                         reinterpret_cast<uintptr_t>(info.AllocationBase), image);
        }
    }
    std::fflush(stderr);
    _invoke_watson(expression, function, file, line, 0);
}
/// Records the crashing instruction and image-relative offset without handling the fault.
LONG WINAPI ReportUnhandled(EXCEPTION_POINTERS* fault) {
    const auto address = fault->ExceptionRecord->ExceptionAddress;
    MEMORY_BASIC_INFORMATION info{};
    if (VirtualQuery(address, &info, sizeof(info))) {
        wchar_t image[MAX_PATH]{};
        GetModuleFileNameW(static_cast<HMODULE>(info.AllocationBase), image, ARRAYSIZE(image));
        const auto offset = reinterpret_cast<uintptr_t>(address) - reinterpret_cast<uintptr_t>(info.AllocationBase);
        std::fprintf(stderr, "ART_WINDOWS_EXCEPTION code=%08lx pc=%p rva=%zx image=%ls\n",
                     fault->ExceptionRecord->ExceptionCode, address, offset, image);
        std::fflush(stderr);
    }
    return EXCEPTION_CONTINUE_SEARCH;
}
/// Encodes a Windows command line argument as the UTF-8 ART option expects.
std::string Utf8(const wchar_t* arg) {
    const int size = WideCharToMultiByte(CP_UTF8, WC_ERR_INVALID_CHARS, arg, -1, nullptr, 0, nullptr, nullptr);
    if (!size) return {};
    std::string value(static_cast<size_t>(size), '\0');
    if (!WideCharToMultiByte(CP_UTF8, WC_ERR_INVALID_CHARS, arg, -1, value.data(), size, nullptr, nullptr)) return {};
    value.pop_back();
    return value;
}

/// Invokes the E0 fixture and preserves Java failures as a nonzero exit status.
bool RunFixture(JNIEnv* env) {
    char class_name[256] = "E0Probe";
    const DWORD length = GetEnvironmentVariableA("WINART_FIXTURE_CLASS", class_name, ARRAYSIZE(class_name));
    if (length >= ARRAYSIZE(class_name)) return false;
    const char* main_class = length ? class_name : "E0Probe";
    jclass probe = env->FindClass(main_class);
    if (!probe || env->ExceptionCheck()) return false;
    wchar_t fixture_dll[32768]{};
    const DWORD dll_length = GetEnvironmentVariableW(L"WINART_FIXTURE_DLL", fixture_dll, ARRAYSIZE(fixture_dll));
    if (dll_length >= ARRAYSIZE(fixture_dll)) return false;
    if (dll_length) {
        if (std::string(main_class) != "DexJniSemantics") return false;
        void* library = dlopen(Utf8(fixture_dll).c_str(), RTLD_NOW);
        if (!library) return false;
        void* native = dlsym(library, "Java_DexJniSemantics_mixed");
        JNINativeMethod method{const_cast<char*>("mixed"), const_cast<char*>("(IJDF)J"), native};
        if (!native || env->RegisterNatives(probe, &method, 1) != JNI_OK) return false;
    }
    jclass string = env->FindClass("java/lang/String");
    if (!string || env->ExceptionCheck()) return false;
    jmethodID main = env->GetStaticMethodID(probe, "main", "([Ljava/lang/String;)V");
    if (!main || env->ExceptionCheck()) return false;
    wchar_t argument[32768]{};
    const DWORD argument_length = GetEnvironmentVariableW(L"WINART_FIXTURE_ARG", argument, ARRAYSIZE(argument));
    if (argument_length >= ARRAYSIZE(argument)) return false;
    jstring value = argument_length ? env->NewString(reinterpret_cast<const jchar*>(argument), argument_length)
                                   : length ? nullptr : env->NewStringUTF("high");
    if (env->ExceptionCheck()) return false;
    jobjectArray args = env->NewObjectArray(value ? 1 : 0, string, value);
    if (!args || env->ExceptionCheck()) return false;
    env->CallStaticVoidMethod(probe, main, args);
    return !env->ExceptionCheck();
}

/// Registers the existing Win32 Framework bridge through its exported host entry point.
bool RegisterHostBridge(JNIEnv* env) {
    wchar_t path[32768]{};
    const DWORD length = GetEnvironmentVariableW(L"WINART_HOST_BRIDGE", path, ARRAYSIZE(path));
    if (!length) return true;
    if (length >= ARRAYSIZE(path)) return false;
    void* module = dlopen(Utf8(path).c_str(), RTLD_NOW);
    if (!module) {
        std::fprintf(stderr, "ART_WINDOWS_HOST_BRIDGE_LOAD_FAIL %s\n", dlerror());
        return false;
    }
    wchar_t embed[64]{};
    const DWORD embed_length = GetEnvironmentVariableW(L"WINART_FIXTURE_EMBED", embed, ARRAYSIZE(embed));
    if (embed_length) {
        using Connect = jboolean (*)(const wchar_t*);
        const auto connect = reinterpret_cast<Connect>(dlsym(module, "winapk_bridge_connect_embed"));
        if (embed_length >= ARRAYSIZE(embed) || !connect || connect(embed) != JNI_TRUE) {
            std::fputs("ART_WINDOWS_HOST_BRIDGE_EMBED_FAIL\n", stderr);
            return false;
        }
    }
    wchar_t libraries[32768]{};
    const DWORD guest_length = GetEnvironmentVariableW(L"WINART_FIXTURE_GUEST", libraries, ARRAYSIZE(libraries));
    if (guest_length) {
        // The fixture supplies the screened APK's own three arm64-v8a libraries.
        const auto helperDir = std::filesystem::path(path).parent_path() / L"guest";
        wchar_t data[32768]{};
        const DWORD data_length = GetEnvironmentVariableW(L"ANDROID_DATA", data, ARRAYSIZE(data));
        using Configure = void (*)(const wchar_t*, const wchar_t*, const wchar_t*, const char*, const char*);
        const auto configure = reinterpret_cast<Configure>(dlsym(module, "winapk_bridge_configure_guest"));
        if (guest_length >= ARRAYSIZE(libraries) || !data_length || data_length >= ARRAYSIZE(data) || !configure) return false;
        configure(libraries, helperDir.c_str(), data, "libhello.so\nlibdependency.so\nlibversion.so", "N1");
    }
    using Register = jboolean (*)(JNIEnv*);
    const auto bind = reinterpret_cast<Register>(dlsym(module, "winapk_bridge_register"));
    if (!bind || bind(env) != JNI_TRUE) {
        std::fputs("ART_WINDOWS_HOST_BRIDGE_REGISTER_FAIL\n", stderr);
        return false;
    }
    std::puts("ART_WINDOWS_HOST_BRIDGE_REGISTER_OK");
    return true;
}

/// Prints the absolute paths of mapped PE modules for the startup receipt.
void ReportModules() {
    HANDLE snapshot = CreateToolhelp32Snapshot(TH32CS_SNAPMODULE, GetCurrentProcessId());
    if (snapshot == INVALID_HANDLE_VALUE) return;
    MODULEENTRY32W entry{};
    entry.dwSize = sizeof(entry);
    if (Module32FirstW(snapshot, &entry)) {
        do {
            const std::string path = Utf8(entry.szExePath);
            if (!path.empty()) std::printf("ART_WINDOWS_LOADED_MODULE %s\n", path.c_str());
        } while (Module32NextW(snapshot, &entry));
    }
    CloseHandle(snapshot);
    std::fflush(stdout);
}

/// Records the pending Java exception even when Java's printStackTrace cannot run.
void ReportJavaException(JNIEnv* env) {
    jthrowable error = env->ExceptionOccurred();
    env->ExceptionClear();
    jclass type = env->GetObjectClass(error);
    jmethodID get_message = type ? env->GetMethodID(type, "getMessage", "()Ljava/lang/String;") : nullptr;
    if (get_message) {
        auto message = static_cast<jstring>(env->CallObjectMethod(error, get_message));
        if (!env->ExceptionCheck() && message) {
            const char* text = env->GetStringUTFChars(message, nullptr);
            if (text) {
                std::fprintf(stderr, "ART_WINDOWS_JAVA_EXCEPTION %s\n", text);
                env->ReleaseStringUTFChars(message, text);
            }
        }
    }
    if (env->ExceptionCheck()) env->ExceptionClear();
    env->Throw(error);
    env->ExceptionDescribe();
}
}

/// Loads one ART DLL in a dedicated process and runs the moving-GC/JNI fixture.
int wmain(int argc, wchar_t** argv) {
    if (argc < 3) {
        std::fputs("usage: art_vm_probe <absolute ART DLL> <VM options...>\n", stderr);
        return 2;
    }
    SetErrorMode(SEM_FAILCRITICALERRORS | SEM_NOGPFAULTERRORBOX);
    SetUnhandledExceptionFilter(ReportUnhandled);
    _set_invalid_parameter_handler(InvalidParameter);
    std::vector<std::string> text;
    for (int i = 2; i < argc; ++i) {
        auto option = Utf8(argv[i]);
        if (option.empty()) return 2;
        text.push_back(std::move(option));
    }
    std::vector<JavaVMOption> options;
    for (auto& option : text) options.push_back({option.data(), nullptr});
    JavaVMInitArgs request{JNI_VERSION_1_6, static_cast<jint>(options.size()), options.data(), JNI_FALSE};

    void* module = dlopen(Utf8(argv[1]).c_str(), RTLD_NOW);
    if (!module) {
        std::fprintf(stderr, "%s\n", dlerror());
        return 2;
    }
    using Create = jint (JNICALL*)(JavaVM**, void**, void*);
    auto create = reinterpret_cast<Create>(dlsym(module, "JNI_CreateJavaVM"));
    if (!create) {
        std::fprintf(stderr, "%s\n", dlerror());
        return 2;
    }
    JavaVM* vm = nullptr;
    void* environment = nullptr;
    std::puts("ART_WINDOWS_VM_CREATE_BEGIN");
    std::fflush(stdout);
    const jint created = create(&vm, &environment, &request);
    if (created != JNI_OK || !vm || !environment) {
        std::fprintf(stderr, "ART_WINDOWS_VM_CREATE_FAIL code=%d\n", created);
        return 1;
    }
    auto* env = static_cast<JNIEnv*>(environment);
    std::puts("ART_WINDOWS_VM_CREATE_OK");
    const bool passed = RegisterHostBridge(env) && RunFixture(env);
    ReportModules();
    if (env->ExceptionCheck()) ReportJavaException(env);
    if (passed) {
        std::puts("ART_WINDOWS_FIXTURE_RETURNED");
        std::fflush(stdout);
    }
    const jint destroyed = vm->DestroyJavaVM();
    if (!passed || destroyed != JNI_OK) return 1;
    std::puts("ART_WINDOWS_PROBE_PROCESS_PASS");
    return 0;
}
