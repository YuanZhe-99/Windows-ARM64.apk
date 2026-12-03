#pragma once

#include <cerrno>
#include <ctime>
#include <thread>
#include <windows.h>

#include "art_wait_windows.h"

inline constexpr int CLOCK_REALTIME = 0;
inline constexpr int CLOCK_MONOTONIC = 1;
inline constexpr int CLOCK_THREAD_CPUTIME_ID = 2;
inline constexpr int CLOCK_PROCESS_CPUTIME_ID = 3;

/// Returns the host time in the same domain used by the Windows wait backend.
inline int clock_gettime(int clock, timespec* result) {
    if (!result) {
        errno = EINVAL;
        return -1;
    }
    if (clock == CLOCK_REALTIME || clock == CLOCK_MONOTONIC) {
        *result = art::windows::ClockTime(clock == CLOCK_REALTIME);
        return 0;
    }
    FILETIME start{}, stop{}, kernel{}, user{};
    BOOL ok{};
    if (clock == CLOCK_THREAD_CPUTIME_ID) {
        ok = GetThreadTimes(GetCurrentThread(), &start, &stop, &kernel, &user);
    } else if (clock == CLOCK_PROCESS_CPUTIME_ID) {
        ok = GetProcessTimes(GetCurrentProcess(), &start, &stop, &kernel, &user);
    }
    if (!ok) {
        errno = EINVAL;
        return -1;
    }
    const uint64_t ticks = ((uint64_t{kernel.dwHighDateTime} << 32) | kernel.dwLowDateTime) +
                           ((uint64_t{user.dwHighDateTime} << 32) | user.dwLowDateTime);
    *result = {static_cast<time_t>(ticks / 10'000'000), static_cast<long>(ticks % 10'000'000 * 100)};
    return 0;
}

/// Sleeps with a relative deadline in the Windows monotonic clock domain.
inline int nanosleep(const timespec* duration, timespec* remaining) {
    if (!duration || duration->tv_sec < 0 || duration->tv_nsec < 0 || duration->tv_nsec >= 1'000'000'000) {
        errno = EINVAL;
        return -1;
    }
    const auto seconds = std::chrono::seconds(duration->tv_sec);
    const auto nanoseconds = std::chrono::nanoseconds(duration->tv_nsec);
    const auto largest = (std::chrono::nanoseconds::max)();
    if (seconds > std::chrono::duration_cast<std::chrono::seconds>(largest - nanoseconds)) {
        errno = EINVAL;
        return -1;
    }
    std::this_thread::sleep_for(seconds + nanoseconds);
    if (remaining) *remaining = {};
    return 0;
}

/// Yields to another runnable Windows thread.
inline int sched_yield() {
    std::this_thread::yield();
    return 0;
}
