#include <jni.h>
#include <nativehelper/JNIHelp.h>
#include <windows.h>

#include <filesystem>
#include <string>
#include <vector>

namespace {
jfieldID file_path;

/// Reads java.io.File paths without going through the host ANSI code page.
std::wstring Path(JNIEnv* env, jstring value) {
    if (!value) return {};
    const jchar* chars = env->GetStringChars(value, nullptr);
    if (!chars) return {};
    std::wstring path(reinterpret_cast<const wchar_t*>(chars), env->GetStringLength(value));
    env->ReleaseStringChars(value, chars);
    if (path.find(L'\0') != path.npos) return {};
    return path;
}

/// Gets the stored path used by the Java File native methods.
std::wstring FilePath(JNIEnv* env, jobject file) {
    auto value = static_cast<jstring>(env->GetObjectField(file, file_path));
    return Path(env, value);
}

/// Resolves the field used by the r84 File native contract.
void Init(JNIEnv* env, jclass) {
    jclass type = env->FindClass("java/io/File");
    if (type) file_path = env->GetFieldID(type, "path", "Ljava/lang/String;");
}

/// Normalizes a Windows path and resolves existing components.
jstring Canonical(JNIEnv* env, jobject, jstring input) {
    const auto path = Path(env, input);
    if (env->ExceptionCheck()) return nullptr;
    std::error_code error;
    const auto canonical = std::filesystem::weakly_canonical(path, error).native();
    if (path.empty() || error) {
        jniThrowException(env, "java/io/IOException", "Could not canonicalize Windows file path");
        return nullptr;
    }
    return env->NewString(reinterpret_cast<const jchar*>(canonical.data()), static_cast<jsize>(canonical.size()));
}

/// Reports Java's existence, directory, regular-file and hidden flags.
jint Attributes(JNIEnv* env, jobject, jstring input) {
    const auto path = Path(env, input);
    if (path.empty()) return 0;
    const DWORD flags = GetFileAttributesW(path.c_str());
    if (flags == INVALID_FILE_ATTRIBUTES) return 0;
    return 1 | ((flags & FILE_ATTRIBUTE_DIRECTORY) ? 4 : 2) | ((flags & FILE_ATTRIBUTE_HIDDEN) ? 8 : 0);
}

/// Returns the last write time in Java epoch milliseconds.
jlong Modified(JNIEnv* env, jobject, jobject file) {
    const auto path = FilePath(env, file);
    WIN32_FILE_ATTRIBUTE_DATA info{};
    if (path.empty() || !GetFileAttributesExW(path.c_str(), GetFileExInfoStandard, &info)) return 0;
    const uint64_t ticks = (uint64_t{info.ftLastWriteTime.dwHighDateTime} << 32) | info.ftLastWriteTime.dwLowDateTime;
    return static_cast<jlong>(ticks / 10'000) - 11'644'473'600'000LL;
}

/// Creates a new file only when the path does not exist.
jboolean Create(JNIEnv* env, jobject, jstring input) {
    const auto path = Path(env, input);
    if (env->ExceptionCheck()) return JNI_FALSE;
    HANDLE file = CreateFileW(path.c_str(), GENERIC_WRITE, FILE_SHARE_READ, nullptr, CREATE_NEW, FILE_ATTRIBUTE_NORMAL, nullptr);
    if (file != INVALID_HANDLE_VALUE) { CloseHandle(file); return JNI_TRUE; }
    if (GetLastError() != ERROR_FILE_EXISTS && GetLastError() != ERROR_ALREADY_EXISTS) {
        jniThrowException(env, "java/io/IOException", "Could not create Windows file exclusively");
    }
    return JNI_FALSE;
}

/// Creates one directory with its inherited Windows permissions.
jboolean Mkdir(JNIEnv* env, jobject, jobject file) {
    const auto path = FilePath(env, file);
    return !path.empty() && CreateDirectoryW(path.c_str(), nullptr) ? JNI_TRUE : JNI_FALSE;
}

/// Lists directory entries using Java UTF-16 names.
jobjectArray List(JNIEnv* env, jobject, jobject file) {
    const auto path = FilePath(env, file);
    if (path.empty()) return nullptr;
    std::error_code error;
    std::vector<std::wstring> names;
    for (std::filesystem::directory_iterator it(path, error), end; !error && it != end; it.increment(error)) {
        names.push_back(it->path().filename().native());
    }
    if (error || names.size() > INT32_MAX) return nullptr;
    jclass string = env->FindClass("java/lang/String");
    if (!string) return nullptr;
    jobjectArray values = env->NewObjectArray(static_cast<jsize>(names.size()), string, nullptr);
    if (!values) return nullptr;
    for (jsize i = 0; i < static_cast<jsize>(names.size()); ++i) {
        const auto& name = names[i];
        jstring value = env->NewString(reinterpret_cast<const jchar*>(name.data()), static_cast<jsize>(name.size()));
        if (!value) return nullptr;
        env->SetObjectArrayElement(values, i, value);
        env->DeleteLocalRef(value);
    }
    return values;
}

/// Sets the host read-only attribute used by java.io.File.
jboolean ReadOnly(JNIEnv* env, jobject, jobject file) {
    const auto path = FilePath(env, file);
    const DWORD old = path.empty() ? INVALID_FILE_ATTRIBUTES : GetFileAttributesW(path.c_str());
    return old != INVALID_FILE_ATTRIBUTES && SetFileAttributesW(path.c_str(), old | FILE_ATTRIBUTE_READONLY) ? JNI_TRUE : JNI_FALSE;
}
}

/// Registers the Windows implementations used by the r84 UnixFileSystem Java class.
void register_java_io_UnixFileSystem(JNIEnv* env) {
    const JNINativeMethod methods[]{
        {"initIDs", "()V", reinterpret_cast<void*>(Init)},
        {"canonicalize0", "(Ljava/lang/String;)Ljava/lang/String;", reinterpret_cast<void*>(Canonical)},
        {"getBooleanAttributes0", "(Ljava/lang/String;)I", reinterpret_cast<void*>(Attributes)},
        {"getLastModifiedTime0", "(Ljava/io/File;)J", reinterpret_cast<void*>(Modified)},
        {"createFileExclusively0", "(Ljava/lang/String;)Z", reinterpret_cast<void*>(Create)},
        {"createDirectory0", "(Ljava/io/File;)Z", reinterpret_cast<void*>(Mkdir)},
        {"list0", "(Ljava/io/File;)[Ljava/lang/String;", reinterpret_cast<void*>(List)},
        {"setReadOnly0", "(Ljava/io/File;)Z", reinterpret_cast<void*>(ReadOnly)},
    };
    jniRegisterNativeMethods(env, "java/io/UnixFileSystem", methods, ARRAYSIZE(methods));
}
