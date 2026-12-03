#include "pthread.h"

#include <memory>
#include <new>
#include <process.h>

namespace {
/// Holds the thread start routine and argument until the new thread takes ownership.
struct Invocation { void* (*entry)(void*); void* argument; };

/// Enters ART through a CRT-managed host thread.
unsigned __stdcall Run(void* opaque) {
    std::unique_ptr<Invocation> start(static_cast<Invocation*>(opaque));
    start->entry(start->argument);
    return 0;
}
}

int pthread_create(pthread_t* thread, const pthread_attr_t* attrs, void* (*entry)(void*), void* argument) {
    constexpr size_t max_stack = UINT_MAX;
    if (!thread || !entry || (attrs && attrs->stack_size > max_stack)) return EINVAL;
    *thread = 0;
    auto* start = new (std::nothrow) Invocation{entry, argument};
    if (!start) return ENOMEM;
    const auto reserve = attrs ? static_cast<unsigned>(attrs->stack_size) : 0u;
    const auto created = _beginthreadex(nullptr, reserve, Run, start,
                                        reserve ? STACK_SIZE_PARAM_IS_A_RESERVATION : 0, nullptr);
    if (!created) {
        const int error = errno;
        delete start;
        return error;
    }
    if (attrs && attrs->detached) CloseHandle(reinterpret_cast<HANDLE>(created));
    else *thread = created;
    return 0;
}

int pthread_join(pthread_t thread, void** result) {
    if (!thread || result) return EINVAL;
    auto handle = reinterpret_cast<HANDLE>(thread);
    if (WaitForSingleObject(handle, INFINITE) != WAIT_OBJECT_0) return EINVAL;
    return CloseHandle(handle) ? 0 : EINVAL;
}
