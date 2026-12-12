#include <nativehelper/JNIHelp.h>
#include <nativehelper/JNIPlatformHelp.h>

#include <windows.h>
#include <Lmcons.h>
#include <io.h>
#include <fcntl.h>
#include <share.h>
#include <sys/stat.h>
#include <cerrno>
#include <cstdlib>
#include <cstring>
#include <mutex>
#include <string>
#include <unordered_map>

namespace {
std::mutex descriptor_owner_mutex;
std::unordered_map<int, jlong> descriptor_owners;
std::mutex environment_mutex;

/// Translates CRT errors used by the supported descriptor operations into Android errno values.
int AndroidErrno(int value) {
    switch (value) {
        case EACCES: return 13;
        case EBADF: return 9;
        case EEXIST: return 17;
        case EINVAL: return 22;
        case EINTR: return 4;
        case EMFILE: return 24;
        case ENOENT: return 2;
        case ENOMEM: return 12;
        case ENOSPC: return 28;
        case ENOTEMPTY: return 39;
        case EPIPE: return 32;
        default: return 5;
    }
}

/// Throws Android's normal checked errno exception for an unsuccessful host operation.
void ThrowErrno(JNIEnv* env, const char* operation, int error) {
    if (env->ExceptionCheck()) return;
    jclass type = env->FindClass("android/system/ErrnoException");
    if (!type) return;
    jmethodID constructor = env->GetMethodID(type, "<init>", "(Ljava/lang/String;I)V");
    if (!constructor) return;
    jstring name = env->NewStringUTF(operation);
    if (!name) return;
    auto object = static_cast<jthrowable>(env->NewObject(type, constructor, name, error));
    if (object) env->Throw(object);
}

/// Copies a Java string to a Windows string and rejects embedded terminators.
bool ReadWide(JNIEnv* env, jstring text, std::wstring& result) {
    if (!text) return false;
    const jchar* chars = env->GetStringChars(text, nullptr);
    if (!chars) return false;
    result.assign(reinterpret_cast<const wchar_t*>(chars), env->GetStringLength(text));
    env->ReleaseStringChars(text, chars);
    return result.find(L'\0') == result.npos;
}

/// Reads the live process environment, including values set by the native launcher.
jstring Getenv(JNIEnv* env, jobject, jstring name) {
    std::wstring key;
    if (!ReadWide(env, name, key) || key.empty() || key.find(L'=') != key.npos) return nullptr;
    const std::lock_guard lock(environment_mutex);
    SetLastError(ERROR_SUCCESS);
    const DWORD size = GetEnvironmentVariableW(key.c_str(), nullptr, 0);
    if (size == 0) return GetLastError() == ERROR_SUCCESS ? env->NewStringUTF("") : nullptr;
    std::wstring value(size, L'\0');
    SetLastError(ERROR_SUCCESS);
    const DWORD length = GetEnvironmentVariableW(key.c_str(), value.data(), size);
    if (length >= size || (length == 0 && GetLastError() != ERROR_SUCCESS)) return nullptr;
    return env->NewString(reinterpret_cast<const jchar*>(value.data()), static_cast<jsize>(length));
}

/// Sets a variable in this Windows process while respecting Android's overwrite flag.
void Setenv(JNIEnv* env, jobject, jstring name, jstring text, jboolean overwrite) {
    std::wstring key, value;
    if (!ReadWide(env, name, key) || key.empty() || key.find(L'=') != key.npos || !ReadWide(env, text, value)) {
        ThrowErrno(env, "setenv", 22);
        return;
    }
    const std::lock_guard lock(environment_mutex);
    if (!overwrite && (GetEnvironmentVariableW(key.c_str(), nullptr, 0) != 0 ||
                       GetLastError() != ERROR_ENVVAR_NOT_FOUND)) return;
    if (!SetEnvironmentVariableW(key.c_str(), value.c_str()))
        ThrowErrno(env, "setenv", GetLastError() == ERROR_NOT_ENOUGH_MEMORY ? 12 : 22);
}

/// Removes a file or an empty directory using a UTF-16 Windows path.
void Remove(JNIEnv* env, jobject, jstring path) {
    std::wstring filename;
    if (!ReadWide(env, path, filename)) { ThrowErrno(env, "remove", 22); return; }
    const DWORD attributes = GetFileAttributesW(filename.c_str());
    if (attributes != INVALID_FILE_ATTRIBUTES &&
        ((attributes & FILE_ATTRIBUTE_DIRECTORY) ? RemoveDirectoryW(filename.c_str()) : DeleteFileW(filename.c_str()))) return;
    int error = 5;
    switch (GetLastError()) {
        case ERROR_PATH_NOT_FOUND: case ERROR_FILE_NOT_FOUND: error = 2; break;
        case ERROR_ACCESS_DENIED: case ERROR_SHARING_VIOLATION: error = 13; break;
        case ERROR_INVALID_NAME: error = 22; break;
        case ERROR_DIR_NOT_EMPTY: error = 39; break;
    }
    ThrowErrno(env, "remove", error);
}

/// Renames a file on the same Windows volume and atomically replaces an existing file.
void Rename(JNIEnv* env, jobject, jstring from, jstring to) {
    std::wstring source, destination;
    if (!ReadWide(env, from, source) || !ReadWide(env, to, destination)) {
        ThrowErrno(env, "rename", 22);
        return;
    }
    if (MoveFileExW(source.c_str(), destination.c_str(), MOVEFILE_REPLACE_EXISTING)) return;
    int error = 5;
    switch (GetLastError()) {
        case ERROR_FILE_NOT_FOUND: case ERROR_PATH_NOT_FOUND: error = 2; break;
        case ERROR_ACCESS_DENIED: case ERROR_SHARING_VIOLATION: error = 13; break;
        case ERROR_NOT_SAME_DEVICE: error = 18; break;
        case ERROR_INVALID_NAME: error = 22; break;
        case ERROR_DIR_NOT_EMPTY: error = 39; break;
    }
    ThrowErrno(env, "rename", error);
}

/// Seeks a CRT descriptor by a signed 64-bit offset using Android SEEK_* values.
jlong Lseek(JNIEnv* env, jobject, jobject descriptor, jlong offset, jint whence) {
    const int fd = jniGetFDFromFileDescriptor(env, descriptor);
    if (env->ExceptionCheck()) return -1;
    if (fd < 0) { ThrowErrno(env, "lseek", 9); return -1; }
    constexpr int origins[]{SEEK_SET, SEEK_CUR, SEEK_END};
    if (whence < 0 || whence > 2) { ThrowErrno(env, "lseek", 22); return -1; }
    const jlong position = _lseeki64(fd, offset, origins[whence]);
    if (position < 0) ThrowErrno(env, "lseek", AndroidErrno(errno));
    return position;
}

/// Returns the runtime's Windows process identifier.
jint Getpid(JNIEnv*, jobject) { return static_cast<jint>(GetCurrentProcessId()); }

/// Returns the runtime's Windows thread identifier.
jint Gettid(JNIEnv*, jobject) { return static_cast<jint>(GetCurrentThreadId()); }

/// Resolves supported Android sysconf selectors to their live Windows values.
jlong Sysconf(JNIEnv* env, jobject, jint name) {
    switch (name) {
        case 96:  // Bionic _SC_NPROCESSORS_CONF
            return GetMaximumProcessorCount(ALL_PROCESSOR_GROUPS);
        case 97:  // Bionic _SC_NPROCESSORS_ONLN
            return GetActiveProcessorCount(ALL_PROCESSOR_GROUPS);
        case 39:  // Bionic _SC_PAGESIZE
        case 40: {  // Bionic _SC_PAGE_SIZE
            SYSTEM_INFO info{};
            GetNativeSystemInfo(&info);
            return info.dwPageSize;
        }
        case 98: {  // Bionic _SC_PHYS_PAGES
            MEMORYSTATUSEX memory{};
            memory.dwLength = sizeof(memory);
            SYSTEM_INFO info{};
            GetNativeSystemInfo(&info);
            if (GlobalMemoryStatusEx(&memory)) return static_cast<jlong>(memory.ullTotalPhys / info.dwPageSize);
            ThrowErrno(env, "sysconf", 5);
            return -1;
        }
        default:
            ThrowErrno(env, "sysconf", 22);
            return -1;
    }
}

/// Identifies the current user by its Windows token's final SID component.
jint Getuid(JNIEnv* env, jobject) {
    HANDLE token{};
    if (!OpenProcessToken(GetCurrentProcess(), TOKEN_QUERY, &token)) { ThrowErrno(env, "getuid", 13); return -1; }
    alignas(TOKEN_USER) unsigned char storage[sizeof(TOKEN_USER) + SECURITY_MAX_SID_SIZE]{};
    DWORD needed{};
    const BOOL ok = GetTokenInformation(token, TokenUser, storage, sizeof(storage), &needed);
    CloseHandle(token);
    if (!ok) { ThrowErrno(env, "getuid", 13); return -1; }
    PSID sid = reinterpret_cast<TOKEN_USER*>(storage)->User.Sid;
    const BYTE count = *GetSidSubAuthorityCount(sid);
    if (!count) { ThrowErrno(env, "getuid", 13); return -1; }
    return static_cast<jint>(*GetSidSubAuthority(sid, count - 1));
}

/// Resolves the current Windows user to libcore's passwd record.
jobject Getpwuid(JNIEnv* env, jobject self, jint id) {
    const jint current = Getuid(env, self);
    if (env->ExceptionCheck()) return nullptr;
    wchar_t name[UNLEN + 1]{};
    DWORD length = ARRAYSIZE(name);
    if (id != current || !GetUserNameW(name, &length)) { ThrowErrno(env, "getpwuid", 2); return nullptr; }
    jclass type = env->FindClass("android/system/StructPasswd");
    if (!type) return nullptr;
    jmethodID constructor = env->GetMethodID(type, "<init>", "(Ljava/lang/String;IILjava/lang/String;Ljava/lang/String;)V");
    if (!constructor) return nullptr;
    jstring user = env->NewString(reinterpret_cast<const jchar*>(name), static_cast<jsize>(length - 1));
    if (!user) return nullptr;
    jstring home_key = env->NewStringUTF("USERPROFILE");
    if (!home_key) return nullptr;
    jstring home = Getenv(env, self, home_key);
    if (env->ExceptionCheck()) return nullptr;
    return env->NewObject(type, constructor, user, id, -1, home, nullptr);
}

/// Describes the native OS and processor in libcore's uname record.
jobject Uname(JNIEnv* env, jobject) {
    using VersionFn = LONG (WINAPI*)(OSVERSIONINFOW*);
    auto query = reinterpret_cast<VersionFn>(GetProcAddress(GetModuleHandleW(L"ntdll.dll"), "RtlGetVersion"));
    OSVERSIONINFOW version{};
    version.dwOSVersionInfoSize = sizeof(version);
    if (!query || query(&version) != 0) { ThrowErrno(env, "uname", 5); return nullptr; }
    wchar_t node[MAX_COMPUTERNAME_LENGTH + 1]{};
    DWORD length = ARRAYSIZE(node);
    if (!GetComputerNameW(node, &length)) { ThrowErrno(env, "uname", 5); return nullptr; }
    jclass type = env->FindClass("android/system/StructUtsname");
    if (!type) return nullptr;
    jmethodID constructor = env->GetMethodID(type, "<init>",
        "(Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;)V");
    if (!constructor) return nullptr;
    const std::string release = std::to_string(version.dwMajorVersion) + "." + std::to_string(version.dwMinorVersion);
    const std::string build = std::to_string(version.dwBuildNumber);
    jstring system = env->NewStringUTF("Windows");
    if (!system) return nullptr;
    jstring host = env->NewString(reinterpret_cast<const jchar*>(node), length);
    if (!host) return nullptr;
    jstring java_release = env->NewStringUTF(release.c_str());
    if (!java_release) return nullptr;
    jstring java_build = env->NewStringUTF(build.c_str());
    if (!java_build) return nullptr;
#ifdef _M_X64
    jstring machine = env->NewStringUTF("x86_64");
#else
    jstring machine = env->NewStringUTF("aarch64");
#endif
    if (!machine) return nullptr;
    return env->NewObject(type, constructor, system, host, java_release, java_build, machine);
}

/// Checks whether a Java descriptor currently points to a Windows console.
jboolean Isatty(JNIEnv* env, jobject, jobject descriptor) {
    return _isatty(jniGetFDFromFileDescriptor(env, descriptor)) ? JNI_TRUE : JNI_FALSE;
}

/// Flushes the file descriptor through the Windows CRT.
void Fsync(JNIEnv* env, jobject, jobject descriptor) {
    if (_commit(jniGetFDFromFileDescriptor(env, descriptor)) < 0) ThrowErrno(env, "fsync", AndroidErrno(errno));
}

/// Converts CRT file metadata to Android's StructStat representation.
jobject StatResult(JNIEnv* env, const struct _stat64& entry) {
    jclass type = env->FindClass("android/system/StructStat");
    if (!type) return nullptr;
    jmethodID constructor = env->GetMethodID(type, "<init>", "(JJIJIIJJJJJJJ)V");
    if (!constructor) return nullptr;
    jvalue fields[13]{};
    fields[0].j = entry.st_dev;
    fields[1].j = entry.st_ino;
    fields[2].i = entry.st_mode;
    fields[3].j = entry.st_nlink;
    fields[4].i = entry.st_uid;
    fields[5].i = entry.st_gid;
    fields[6].j = entry.st_rdev;
    fields[7].j = entry.st_size;
    fields[8].j = entry.st_atime;
    fields[9].j = entry.st_mtime;
    fields[10].j = entry.st_ctime;
    return env->NewObjectA(type, constructor, fields);
}

/// Resolves a Java path via the wide Windows CRT stat function.
jobject Stat(JNIEnv* env, jobject, jstring path) {
    if (!path) { ThrowErrno(env, "stat", 22); return nullptr; }
    const jchar* chars = env->GetStringChars(path, nullptr);
    if (!chars) return nullptr;
    std::wstring filename(reinterpret_cast<const wchar_t*>(chars), env->GetStringLength(path));
    env->ReleaseStringChars(path, chars);
    if (filename.find(L'\0') != filename.npos) { ThrowErrno(env, "stat", 22); return nullptr; }
    struct _stat64 entry{};
    if (_wstat64(filename.c_str(), &entry)) { ThrowErrno(env, "stat", AndroidErrno(errno)); return nullptr; }
    return StatResult(env, entry);
}

/// Checks Android existence, read and write access modes through the wide CRT.
jboolean Access(JNIEnv* env, jobject, jstring path, jint mode) {
    if (!path || (mode & ~6)) { ThrowErrno(env, "access", 22); return JNI_FALSE; }
    const jchar* chars = env->GetStringChars(path, nullptr);
    if (!chars) return JNI_FALSE;
    const std::wstring filename(reinterpret_cast<const wchar_t*>(chars), env->GetStringLength(path));
    env->ReleaseStringChars(path, chars);
    if (filename.find(L'\0') != filename.npos) { ThrowErrno(env, "access", 22); return JNI_FALSE; }
    if (_waccess(filename.c_str(), mode) == 0) return JNI_TRUE;
    ThrowErrno(env, "access", AndroidErrno(errno));
    return JNI_FALSE;
}

/// Formats a supported Android errno with the corresponding Windows CRT message.
jstring Strerror(JNIEnv* env, jobject, jint error) {
    for (const int code : {EINTR, EIO, EBADF, ENOMEM, EACCES, EEXIST, EINVAL, EMFILE, ENOSPC, EPIPE, ENOENT, ENOTEMPTY}) {
        if (AndroidErrno(code) != error) continue;
        char text[160]{};
        if (strerror_s(text, ARRAYSIZE(text), code) == 0) return env->NewStringUTF(text);
    }
    const auto message = "Unknown error " + std::to_string(error);
    return env->NewStringUTF(message.c_str());
}

/// Resolves an existing CRT descriptor's metadata.
jobject Fstat(JNIEnv* env, jobject, jobject descriptor) {
    const int fd = jniGetFDFromFileDescriptor(env, descriptor);
    if (env->ExceptionCheck()) return nullptr;
    struct _stat64 entry{};
    if (fd < 0) { ThrowErrno(env, "fstat", 9); return nullptr; }
    if (_fstat64(fd, &entry)) { ThrowErrno(env, "fstat", AndroidErrno(errno)); return nullptr; }
    return StatResult(env, entry);
}

/// Opens a Windows CRT file using the supported Android file flags.
jobject Open(JNIEnv* env, jobject, jstring path, jint flags, jint mode) {
    if (!path) { ThrowErrno(env, "open", 22); return nullptr; }
    const jchar* chars = env->GetStringChars(path, nullptr);
    if (!chars) return nullptr;
    const std::wstring filename(reinterpret_cast<const wchar_t*>(chars), env->GetStringLength(path));
    env->ReleaseStringChars(path, chars);
    constexpr int accepted = 3 | 64 | 128 | 512 | 1024 | 524288;
    if ((flags & ~accepted) || (flags & 3) == 3 || filename.find(L'\0') != filename.npos) {
        ThrowErrno(env, "open", 22);
        return nullptr;
    }
    int options = _O_BINARY | _O_NOINHERIT | (flags & 3);
    if (flags & 64) options |= _O_CREAT;
    if (flags & 128) options |= _O_EXCL;
    if (flags & 512) options |= _O_TRUNC;
    if (flags & 1024) options |= _O_APPEND;
    int fd = -1;
    const int status = _wsopen_s(&fd, filename.c_str(), options, _SH_DENYNO,
                                  _S_IREAD | ((mode & 0222) ? _S_IWRITE : 0));
    if (status) { ThrowErrno(env, "open", AndroidErrno(status)); return nullptr; }
    jobject descriptor = jniCreateFileDescriptor(env, fd);
    if (!descriptor) _close(fd);
    return descriptor;
}

/// Releases the Windows CRT file descriptor and invalidates its Java wrapper.
void Close(JNIEnv* env, jobject, jobject descriptor) {
    const int fd = jniGetFDFromFileDescriptor(env, descriptor);
    if (env->ExceptionCheck()) return;
    if (fd < 0) { ThrowErrno(env, "close", 9); return; }
    jclass type = env->GetObjectClass(descriptor);
    if (!type) return;
    const jmethodID owner = env->GetMethodID(type, "getOwnerId$", "()J");
    if (!owner) return;
    const jlong expected = env->CallLongMethod(descriptor, owner);
    if (env->ExceptionCheck()) return;
    bool matched;
    {
        const std::lock_guard lock(descriptor_owner_mutex);
        const auto tracked = descriptor_owners.find(fd);
        matched = (tracked == descriptor_owners.end() ? 0 : tracked->second) == expected;
        if (matched && tracked != descriptor_owners.end()) descriptor_owners.erase(tracked);
    }
    if (!matched) { ThrowErrno(env, "close", 22); return; }
    jniSetFileDescriptorOfFD(env, descriptor, -1);
    if (_close(fd)) ThrowErrno(env, "close", AndroidErrno(errno));
}

/// Exchanges a descriptor owner only if the recorded tag matches the caller's expected tag.
void ExchangeDescriptorOwner(JNIEnv* env, jobject, jobject descriptor, jlong expected, jlong replacement) {
    const int fd = jniGetFDFromFileDescriptor(env, descriptor);
    if (env->ExceptionCheck()) return;
    if (fd < 0) { ThrowErrno(env, "android_fdsan_exchange_owner_tag", 9); return; }
    bool matched;
    {
        const std::lock_guard lock(descriptor_owner_mutex);
        const auto tracked = descriptor_owners.find(fd);
        matched = (tracked == descriptor_owners.end() ? 0 : tracked->second) == expected;
        if (matched) {
            if (replacement) descriptor_owners.insert_or_assign(fd, replacement);
            else if (tracked != descriptor_owners.end()) descriptor_owners.erase(tracked);
        }
    }
    if (!matched) ThrowErrno(env, "android_fdsan_exchange_owner_tag", 22);
}

/// Transfers bytes through a CRT descriptor, checking the Java array span first.
template<bool write>
jint TransferBytes(JNIEnv* env, jobject, jobject descriptor, jobject storage, jint offset, jint count) {
    const int fd = jniGetFDFromFileDescriptor(env, descriptor);
    if (env->ExceptionCheck()) return -1;
    const char* operation = write ? "write" : "read";
    if (fd < 0) { ThrowErrno(env, operation, 9); return -1; }
    jclass array_type = env->FindClass("[B");
    if (!array_type) return -1;
    if (!storage || !env->IsInstanceOf(storage, array_type)) { ThrowErrno(env, operation, 22); return -1; }
    auto array = static_cast<jbyteArray>(storage);
    const auto length = env->GetArrayLength(array);
    if (offset < 0 || count < 0 || offset > length || count > length - offset) {
        ThrowErrno(env, operation, 22);
        return -1;
    }
    if (count == 0) return 0;
    jbyte* bytes = env->GetByteArrayElements(array, nullptr);
    if (!bytes) return -1;
    const int result = write ? _write(fd, bytes + offset, count) : _read(fd, bytes + offset, count);
    const int io_errno = errno;
    env->ReleaseByteArrayElements(array, bytes, write || result < 0 ? JNI_ABORT : 0);
    if (result < 0) ThrowErrno(env, operation, AndroidErrno(io_errno));
    return result;
}

/// Requests cancellation of pending I/O on a live Windows file handle.
void SignalBlockedThreads(JNIEnv* env, jclass, jobject descriptor) {
    const int fd = jniGetFDFromFileDescriptor(env, descriptor);
    if (env->ExceptionCheck()) return;
    if (fd < 0) { ThrowErrno(env, "CancelIoEx", 9); return; }
    const auto handle = reinterpret_cast<HANDLE>(_get_osfhandle(fd));
    if (handle == INVALID_HANDLE_VALUE) { ThrowErrno(env, "CancelIoEx", 9); return; }
    if (!CancelIoEx(handle, nullptr) && GetLastError() != ERROR_NOT_FOUND) ThrowErrno(env, "CancelIoEx", 5);
}
}

/// Binds the Windows libcore operations implemented by the host adapter.
void register_libcore_io_Linux(JNIEnv* env) {
    static const JNINativeMethod methods[]{
        {"getenv", "(Ljava/lang/String;)Ljava/lang/String;", reinterpret_cast<void*>(Getenv)},
        {"setenv", "(Ljava/lang/String;Ljava/lang/String;Z)V", reinterpret_cast<void*>(Setenv)},
        {"remove", "(Ljava/lang/String;)V", reinterpret_cast<void*>(Remove)},
        {"rename", "(Ljava/lang/String;Ljava/lang/String;)V", reinterpret_cast<void*>(Rename)},
        {"lseek", "(Ljava/io/FileDescriptor;JI)J", reinterpret_cast<void*>(Lseek)},
        {"getpid", "()I", reinterpret_cast<void*>(Getpid)},
        {"gettid", "()I", reinterpret_cast<void*>(Gettid)},
        {"sysconf", "(I)J", reinterpret_cast<void*>(Sysconf)},
        {"getuid", "()I", reinterpret_cast<void*>(Getuid)},
        {"getpwuid", "(I)Landroid/system/StructPasswd;", reinterpret_cast<void*>(Getpwuid)},
        {"uname", "()Landroid/system/StructUtsname;", reinterpret_cast<void*>(Uname)},
        {"isatty", "(Ljava/io/FileDescriptor;)Z", reinterpret_cast<void*>(Isatty)},
        {"fsync", "(Ljava/io/FileDescriptor;)V", reinterpret_cast<void*>(Fsync)},
        {"access", "(Ljava/lang/String;I)Z", reinterpret_cast<void*>(Access)},
        {"strerror", "(I)Ljava/lang/String;", reinterpret_cast<void*>(Strerror)},
        {"stat", "(Ljava/lang/String;)Landroid/system/StructStat;", reinterpret_cast<void*>(Stat)},
        {"fstat", "(Ljava/io/FileDescriptor;)Landroid/system/StructStat;", reinterpret_cast<void*>(Fstat)},
        {"open", "(Ljava/lang/String;II)Ljava/io/FileDescriptor;", reinterpret_cast<void*>(Open)},
        {"close", "(Ljava/io/FileDescriptor;)V", reinterpret_cast<void*>(Close)},
        {"android_fdsan_exchange_owner_tag", "(Ljava/io/FileDescriptor;JJ)V", reinterpret_cast<void*>(ExchangeDescriptorOwner)},
        {"readBytes", "(Ljava/io/FileDescriptor;Ljava/lang/Object;II)I", reinterpret_cast<void*>(TransferBytes<false>)},
        {"writeBytes", "(Ljava/io/FileDescriptor;Ljava/lang/Object;II)I", reinterpret_cast<void*>(TransferBytes<true>)},
    };
    jniRegisterNativeMethods(env, "libcore/io/Linux", methods, ARRAYSIZE(methods));
}

/// Registers Windows asynchronous cancellation in place of the POSIX signal monitor.
void register_libcore_io_AsynchronousCloseMonitor(JNIEnv* env) {
    const JNINativeMethod methods[]{
        {"signalBlockedThreads", "(Ljava/io/FileDescriptor;)V", reinterpret_cast<void*>(SignalBlockedThreads)},
    };
    jniRegisterNativeMethods(env, "libcore/io/AsynchronousCloseMonitor", methods, ARRAYSIZE(methods));
}
