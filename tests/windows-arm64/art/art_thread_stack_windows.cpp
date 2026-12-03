#include <windows.h>
#include <cstdint>
#include <cstdio>

#include "pthread.h"

namespace {
/// Records a host thread's actual stack reserve and validates its active frame.
void* InspectStack(void* output) {
    ULONG_PTR low{};
    ULONG_PTR high{};
    GetCurrentThreadStackLimits(&low, &high);
    const auto frame = reinterpret_cast<uintptr_t>(&low);
    MEMORY_BASIC_INFORMATION stack{};
    if (!(low < frame && frame < high) || !VirtualQuery(&low, &stack, sizeof(stack)) ||
        stack.State != MEM_COMMIT || stack.Type != MEM_PRIVATE) return nullptr;
    const auto reserved = reinterpret_cast<uintptr_t>(stack.AllocationBase);
    if (reserved <= low && frame > reserved) *static_cast<size_t*>(output) = high - reserved;
    return nullptr;
}
}

/// Starts a CRT host thread through the ART thread helper and checks the reserved stack.
int main() {
    pthread_attr_t attrs;
    pthread_t thread{};
    size_t parent{};
    size_t worker{};
    constexpr size_t requested = 2 * 1024 * 1024;
    InspectStack(&parent);
    if (!parent || pthread_attr_init(&attrs) != 0 || pthread_attr_setstacksize(&attrs, requested) != 0 ||
        pthread_create(&thread, &attrs, InspectStack, &worker) != 0 || pthread_attr_destroy(&attrs) != 0 ||
        pthread_join(thread, nullptr) != 0 || worker < requested) return 1;
    std::printf("Windows thread stack limits PASS main=%zu worker=%zu\n", parent, worker);
    return 0;
}
