#include <nativehelper/JNIHelp.h>
#include <nativehelper/JNIPlatformHelp.h>

#include <windows.h>
#include <io.h>

namespace {
/// Returns the file-offset alignment for MapViewOfFile.
jlong JNICALL MappingGranularity(JNIEnv*, jclass) {
    SYSTEM_INFO info{};
    GetNativeSystemInfo(&info);
    return info.dwAllocationGranularity;
}

/// Maps an existing CRT file into the ART process for read-only Java NIO access.
jlong JNICALL Map(JNIEnv* env, jobject channel, jint mode, jlong offset, jlong length) {
    if (mode != 0 || offset < 0 || length <= 0) {
        jniThrowException(env, "java/io/IOException", "Only read-only nonempty Windows mappings are supported");
        return 0;
    }
    jclass type = env->GetObjectClass(channel);
    if (!type) return 0;
    jfieldID fd_field = env->GetFieldID(type, "fd", "Ljava/io/FileDescriptor;");
    if (!fd_field) return 0;
    jobject descriptor = env->GetObjectField(channel, fd_field);
    const int fd = jniGetFDFromFileDescriptor(env, descriptor);
    if (env->ExceptionCheck()) return 0;
    HANDLE mapping = fd < 0 ? nullptr : CreateFileMappingW(reinterpret_cast<HANDLE>(_get_osfhandle(fd)),
        nullptr, PAGE_READONLY, 0, 0, nullptr);
    if (!mapping) {
        jniThrowException(env, "java/io/IOException", "Could not open a Windows file mapping");
        return 0;
    }
    const auto position = static_cast<unsigned long long>(offset);
    const void* address = MapViewOfFile(mapping, FILE_MAP_READ, static_cast<DWORD>(position >> 32),
        static_cast<DWORD>(position), static_cast<SIZE_T>(length));
    CloseHandle(mapping);
    if (!address) jniThrowException(env, "java/io/IOException", "Could not map the requested file range");
    return reinterpret_cast<jlong>(address);
}

/// Releases a view previously created by MapViewOfFile.
jint JNICALL Unmap(JNIEnv*, jclass, jlong address, jlong) {
    return UnmapViewOfFile(reinterpret_cast<const void*>(address)) ? 0 : -1;
}

/// Reads the size of a Java NIO file without moving its current position.
jlong JNICALL Size(JNIEnv* env, jclass, jobject descriptor) {
    const int fd = jniGetFDFromFileDescriptor(env, descriptor);
    if (env->ExceptionCheck()) return -1;
    const jlong size = fd < 0 ? -1 : _filelengthi64(fd);
    if (size < 0) jniThrowException(env, "java/io/IOException", "Could not read Windows file size");
    return size;
}

/// Identifies an in-process native thread for Java NIO interruption tracking.
jlong JNICALL CurrentThreadId(JNIEnv*, jclass) {
    return GetCurrentThreadId();
}

/// Cancels synchronous I/O on the tracked Windows thread.
void JNICALL Signal(JNIEnv* env, jclass, jlong id) {
    HANDLE thread = OpenThread(THREAD_TERMINATE | THREAD_QUERY_LIMITED_INFORMATION, FALSE, static_cast<DWORD>(id));
    if (!thread) {
        if (GetLastError() != ERROR_INVALID_PARAMETER) {
            jniThrowException(env, "java/io/IOException", "Could not open the Windows I/O thread");
        }
        return;
    }
    if (GetProcessIdOfThread(thread) != GetCurrentProcessId()) {
        CloseHandle(thread);
        jniThrowException(env, "java/io/IOException", "The Windows I/O thread is outside this process");
        return;
    }
    if (!CancelSynchronousIo(thread) && GetLastError() != ERROR_NOT_FOUND) {
        jniThrowException(env, "java/io/IOException", "Could not cancel Windows synchronous I/O");
    }
    CloseHandle(thread);
}
}  // namespace

/// Binds the read-only ART NIO channel mapping operations used by ICU.
void register_winart_nio_mapping(JNIEnv* env) {
    const JNINativeMethod channel[]{
        {"initIDs", "()J", reinterpret_cast<void*>(MappingGranularity)},
        {"map0", "(IJJ)J", reinterpret_cast<void*>(Map)},
        {"unmap0", "(JJ)I", reinterpret_cast<void*>(Unmap)},
    };
    const JNINativeMethod dispatcher[]{{"size0", "(Ljava/io/FileDescriptor;)J", reinterpret_cast<void*>(Size)}};
    const JNINativeMethod thread[]{
        {"current", "()J", reinterpret_cast<void*>(CurrentThreadId)},
        {"signal", "(J)V", reinterpret_cast<void*>(Signal)},
    };
    jniRegisterNativeMethods(env, "sun/nio/ch/NativeThread", thread, ARRAYSIZE(thread));
    if (!env->ExceptionCheck()) {
        jniRegisterNativeMethods(env, "sun/nio/ch/FileChannelImpl", channel, ARRAYSIZE(channel));
    }
    if (!env->ExceptionCheck()) {
        jniRegisterNativeMethods(env, "sun/nio/ch/FileDispatcherImpl", dispatcher, ARRAYSIZE(dispatcher));
    }
}
