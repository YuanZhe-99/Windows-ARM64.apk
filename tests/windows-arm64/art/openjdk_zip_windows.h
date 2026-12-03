#pragma once

#include <errno.h>
#include <fcntl.h>
#include <io.h>
#include <stdint.h>
#include <stdlib.h>
#include <wchar.h>
#include <windows.h>
#include <jni.h>
#include "jni_util.h"
#include "jlong.h"

/* r84 selects the narrow pointer conversion on LLP64. Only pointers use intptr_t here. */
#undef jlong_to_ptr
#undef ptr_to_jlong
#define jlong_to_ptr(value) ((void*)(intptr_t)(value))
#define ptr_to_jlong(value) ((jlong)(intptr_t)(value))

/* Opens the Java UTF-16 path as a binary CRT descriptor for the r84 ZIP reader. */
static inline int WinArtZipOpen(JNIEnv* env, jstring path) {
    const jsize size = (*env)->GetStringLength(env, path);
    wchar_t* name = malloc(((size_t)size + 1) * sizeof(wchar_t));
    if (!name) {
        JNU_ThrowOutOfMemoryError(env, "ZIP filename");
        return -1;
    }
    (*env)->GetStringRegion(env, path, 0, size, (jchar*)name);
    name[size] = L'\0';
    int result = -1;
    if (!(*env)->ExceptionCheck(env) && !wmemchr(name, L'\0', (size_t)size)) {
        result = _wopen(name, _O_RDONLY | _O_BINARY | _O_NOINHERIT);
    }
    free(name);
    return result;
}

/* Preserves a pending exception or reports the original UTF-16 filename. */
static inline void WinArtZipThrowFileNotFound(JNIEnv* env, jstring path) {
    if ((*env)->ExceptionCheck(env)) return;
    jobject error = JNU_NewObjectByName(env, "java/io/FileNotFoundException", "(Ljava/lang/String;)V", path);
    if (error) (*env)->Throw(env, error);
}

/* Reads at a 64-bit offset using the Win32 handle owned by the CRT descriptor. */
static inline int WinArtZipRead(int fd, void* buffer, int bytes, jlong offset) {
    const intptr_t handle = _get_osfhandle(fd);
    if (handle == -1 || offset < 0 || bytes < 0) {
        errno = handle == -1 ? EBADF : EINVAL;
        return -1;
    }
    OVERLAPPED position = {0};
    position.Offset = (DWORD)offset;
    position.OffsetHigh = (DWORD)((uint64_t)offset >> 32);
    DWORD actual = 0;
    if (ReadFile((HANDLE)handle, buffer, (DWORD)bytes, &actual, &position)) return (int)actual;
    if (GetLastError() == ERROR_HANDLE_EOF) return 0;
    errno = EIO;
    return -1;
}
