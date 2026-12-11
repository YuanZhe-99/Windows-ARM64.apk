#include <jni.h>
#include <nativehelper/JNIHelp.h>
#include <nativehelper/JNIPlatformHelp.h>
#include <windows.h>
#include <io.h>

#include <algorithm>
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

/// Estimates how many bytes a CRT file stream can read without advancing its position.
jint Available(JNIEnv* env, jobject stream) {
    static const jfieldID stream_fd = [&] {
        jclass type = env->FindClass("java/io/FileInputStream");
        const jfieldID result = type ? env->GetFieldID(type, "fd", "Ljava/io/FileDescriptor;") : nullptr;
        if (type) env->DeleteLocalRef(type);
        return result;
    }();
    if (!stream_fd) return 0;
    const jobject descriptor = env->GetObjectField(stream, stream_fd);
    const int fd = descriptor ? jniGetFDFromFileDescriptor(env, descriptor) : -1;
    if (env->ExceptionCheck()) return 0;
    const HANDLE handle = fd >= 0 ? reinterpret_cast<HANDLE>(_get_osfhandle(fd)) : INVALID_HANDLE_VALUE;
    if (handle != INVALID_HANDLE_VALUE) {
        switch (GetFileType(handle)) {
            case FILE_TYPE_DISK: {
                LARGE_INTEGER size{}, position{};
                if (GetFileSizeEx(handle, &size) && SetFilePointerEx(handle, {}, &position, FILE_CURRENT)) {
                    return static_cast<jint>(std::clamp<LONGLONG>(size.QuadPart - position.QuadPart, 0, INT32_MAX));
                }
                break;
            }
            case FILE_TYPE_PIPE: {
                DWORD available{};
                if (PeekNamedPipe(handle, nullptr, 0, nullptr, &available, nullptr))
                    return static_cast<jint>(std::min<DWORD>(available, INT32_MAX));
                if (GetLastError() == ERROR_BROKEN_PIPE) return 0;
                break;
            }
            case FILE_TYPE_CHAR: return 0;
        }
    }
    jniThrowException(env, "java/io/IOException", "Could not determine available stream bytes");
    return 0;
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

/// Binds FileInputStream's nonblocking byte-count query for buffered reads.
void register_java_io_FileInputStream(JNIEnv* env) {
    jclass type = env->FindClass("java/io/FileInputStream");
    if (!type) return;
    const JNINativeMethod method{"available0", "()I", reinterpret_cast<void*>(Available)};
    env->RegisterNatives(type, &method, 1);
}
