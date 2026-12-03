#pragma once

#include <cerrno>
#include <climits>
#include <cstdint>

#include "art_tls_windows.h"

using pthread_t = uintptr_t;
using pthread_key_t = art::windows::ThreadSlot;

/// Stores only the pthread attributes used by the ART runtime and thread pool.
struct pthread_attr_t { size_t stack_size{}; bool detached{}; };
inline constexpr int PTHREAD_CREATE_JOINABLE = 0;
inline constexpr int PTHREAD_CREATE_DETACHED = 1;
inline constexpr size_t PTHREAD_STACK_MIN = 64 * 1024;

/// Initializes an ART host thread using the default stack reserve.
inline int pthread_attr_init(pthread_attr_t* attrs) { *attrs = {}; return 0; }

/// Releases the POD attributes after creation.
inline int pthread_attr_destroy(pthread_attr_t* attrs) { *attrs = {}; return 0; }

/// Specifies whether ART retains a handle for joining the thread.
inline int pthread_attr_setdetachstate(pthread_attr_t* attrs, int state) {
    if (state != PTHREAD_CREATE_JOINABLE && state != PTHREAD_CREATE_DETACHED) return EINVAL;
    attrs->detached = state == PTHREAD_CREATE_DETACHED;
    return 0;
}

/// Sets the stack reservation, which Windows rounds to its allocation granularity.
inline int pthread_attr_setstacksize(pthread_attr_t* attrs, size_t reserve) {
    if (!reserve || reserve > UINT_MAX) return EINVAL;
    attrs->stack_size = reserve;
    return 0;
}

/// Returns an ID for current-thread bookkeeping; this value is never a join handle.
inline pthread_t pthread_self() { return GetCurrentThreadId(); }

/// Starts an ART thread and publishes a join handle only for joinable threads.
int pthread_create(pthread_t* thread, const pthread_attr_t* attrs, void* (*entry)(void*), void* argument);

/// Waits for a joinable ART thread and consumes its handle. ART ignores return pointers.
int pthread_join(pthread_t thread, void** result);

/// Allocates the FLS key used for ART's current-thread binding.
inline int pthread_key_create(pthread_key_t* key, void (*destroy)(void*)) {
    return art::windows::CreateThreadSlot(key, destroy);
}

/// Releases ART's current-thread key after the runtime detaches its threads.
inline int pthread_key_delete(pthread_key_t& key) {
    return art::windows::DeleteThreadSlot(&key);
}

/// Reads the ART Thread attached to the current host thread.
inline void* pthread_getspecific(pthread_key_t key) {
    return art::windows::GetThreadSlot(key);
}

/// Sets or clears the current host thread's ART Thread binding.
inline int pthread_setspecific(pthread_key_t key, void* value) {
    return art::windows::SetThreadSlot(key, value);
}
