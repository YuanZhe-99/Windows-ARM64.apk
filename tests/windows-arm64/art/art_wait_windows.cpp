#include "art_wait_windows.h"

#include <algorithm>
#include <cerrno>
#include <chrono>
#include <climits>
#include <condition_variable>
#include <limits>
#include <mutex>

namespace art::windows {
namespace {
constexpr long kNanoseconds = 1'000'000'000;

/// Stores one host thread's wait on its stack for the lifetime of Futex.
struct Waiter {
    volatile int* address;
    uint32_t mask;
    std::condition_variable condition;
    Waiter* next;
    bool woken = false;
};

std::mutex wait_mutex;
Waiter* head = nullptr;

/// Reports an error through ART's futex return convention.
int Fail(int error) {
    errno = error;
    return -1;
}

/// Checks the alignment required by the host atomic load.
bool ValidAddress(volatile int* address) {
    return address && reinterpret_cast<uintptr_t>(address) % alignof(int) == 0;
}

/// Adds a nonnegative relative timeout to a clock sample without overflow.
timespec AddTimeout(timespec now, const timespec& timeout) {
    constexpr auto max = (std::numeric_limits<time_t>::max)();
    const long nanoseconds = now.tv_nsec + timeout.tv_nsec;
    const time_t carry = nanoseconds / kNanoseconds;
    if (timeout.tv_sec > max - now.tv_sec - carry) return {max, kNanoseconds - 1};
    return {now.tv_sec + timeout.tv_sec + carry, nanoseconds % kNanoseconds};
}

/// Computes a bounded wait slice while keeping the original deadline.
std::chrono::nanoseconds Remaining(const timespec& deadline, bool realtime) {
    const timespec now = ClockTime(realtime);
    const time_t seconds = deadline.tv_sec - now.tv_sec;
    if (seconds > 1) return std::chrono::seconds(1);
    if (seconds < 0) return std::chrono::nanoseconds::zero();
    return std::chrono::nanoseconds(
        std::clamp(seconds * kNanoseconds + deadline.tv_nsec - now.tv_nsec, 0LL, 1'000'000'000LL));
}

/// Waits only if the futex word still matches the caller's expected value.
int Wait(volatile int* address, int expected, uint32_t mask, const timespec* timeout,
         bool absolute, bool realtime) {
    timespec deadline{};
    if (timeout) {
        if (timeout->tv_sec < 0 || timeout->tv_nsec < 0 || timeout->tv_nsec >= kNanoseconds) {
            return Fail(EINVAL);
        }
        deadline = absolute ? *timeout : AddTimeout(ClockTime(false), *timeout);
    }
    std::unique_lock lock(wait_mutex);
    if (__atomic_load_n(address, __ATOMIC_RELAXED) != expected) return Fail(EAGAIN);
    Waiter waiter{address, mask, {}, head};
    head = &waiter;
    while (!waiter.woken) {
        if (!timeout) {
            waiter.condition.wait(lock);
            continue;
        }
        const auto delay = Remaining(deadline, realtime);
        if (delay == std::chrono::nanoseconds::zero()) break;
        waiter.condition.wait_for(lock, delay);
    }
    if (waiter.woken) return 0;
    Waiter** link = &head;
    while (*link != &waiter) link = &(*link)->next;
    *link = waiter.next;
    return Fail(ETIMEDOUT);
}

/// Wakes matching waiters or moves them to the guard word before releasing the registry lock.
int WakeOrMove(volatile int* address, int wake_count, uint32_t mask,
               volatile int* destination, int move_count) {
    std::lock_guard lock(wait_mutex);
    int affected = 0;
    Waiter** link = &head;
    while (*link && (wake_count || move_count)) {
        Waiter* waiter = *link;
        if (waiter->address == address && (waiter->mask & mask)) {
            if (wake_count) {
                *link = waiter->next;
                waiter->woken = true;
                waiter->condition.notify_one();
                --wake_count;
                ++affected;
                continue;
            }
            waiter->address = destination;
            --move_count;
            ++affected;
        }
        link = &waiter->next;
    }
    return affected;
}
}

timespec ClockTime(bool realtime) {
    using namespace std::chrono;
    const auto ns = realtime ? duration_cast<nanoseconds>(system_clock::now().time_since_epoch())
                             : duration_cast<nanoseconds>(steady_clock::now().time_since_epoch());
    const auto seconds = duration_cast<std::chrono::seconds>(ns);
    return {seconds.count(), static_cast<long>((ns - seconds).count())};
}

int Futex(volatile int* address, int operation, int value, const timespec* timeout,
          volatile int* destination, uint32_t mask) {
    if (!ValidAddress(address)) return Fail(EINVAL);
    switch (operation) {
        case kWait:
            return Wait(address, value, UINT32_MAX, timeout, false, false);
        case kWaitBitset:
        case kWaitBitset | kRealtime:
            if (!mask) return Fail(EINVAL);
            return Wait(address, value, mask, timeout, true, (operation & kRealtime) != 0);
        case kWake:
        case kWakeBitset:
            if (operation == kWake) mask = UINT32_MAX;
            if (value < 0 || !mask) return Fail(EINVAL);
            return WakeOrMove(address, value, mask, nullptr, 0);
        case kRequeue: {
            const auto count = reinterpret_cast<uintptr_t>(timeout);
            if (value < 0 || count > static_cast<uintptr_t>(INT_MAX - value) ||
                !ValidAddress(destination) || destination == address) return Fail(EINVAL);
            return WakeOrMove(address, value, UINT32_MAX, destination, static_cast<int>(count));
        }
        default:
            return Fail(ENOSYS);
    }
}

#ifdef ART_WINDOWS_WAIT_TESTING
size_t QueuedWaiters(volatile int* address) {
    std::lock_guard lock(wait_mutex);
    size_t count = 0;
    for (Waiter* waiter = head; waiter; waiter = waiter->next) {
        if (waiter->address == address) ++count;
    }
    return count;
}
#endif
}
