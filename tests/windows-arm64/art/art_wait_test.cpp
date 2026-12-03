#include "art_wait_windows.h"
#include "sys/time.h"

#include <atomic>
#include <cerrno>
#include <chrono>
#include <cstdio>
#include <thread>

namespace {
using namespace art::windows;
using namespace std::chrono_literals;

/// Validates the runtime clock names against the host domains used by waits.
bool CheckClocks() {
    timespec initial{}, later{}, process{}, thread{}, wall{};
    const timespec delay{0, 2'000'000};
    return clock_gettime(CLOCK_MONOTONIC, &initial) == 0 && nanosleep(&delay, nullptr) == 0 &&
        clock_gettime(CLOCK_MONOTONIC, &later) == 0 &&
        (later.tv_sec - initial.tv_sec) * 1'000'000'000 + later.tv_nsec - initial.tv_nsec >= delay.tv_nsec &&
        clock_gettime(CLOCK_REALTIME, &wall) == 0 && wall.tv_sec >= 1'600'000'000 &&
        clock_gettime(CLOCK_PROCESS_CPUTIME_ID, &process) == 0 &&
        clock_gettime(CLOCK_THREAD_CPUTIME_ID, &thread) == 0 && clock_gettime(-1, &thread) == -1 && errno == EINVAL;
}

/// Waits until all workers have been registered with the adapter.
bool AllQueued(volatile int* word, size_t count) {
    const auto deadline = std::chrono::steady_clock::now() + 3s;
    while (QueuedWaiters(word) != count) {
        if (std::chrono::steady_clock::now() >= deadline) return false;
        std::this_thread::sleep_for(1ms);
    }
    return true;
}

/// Tests mismatched state, relative and absolute timeouts, and invalid operations.
bool CheckTimeouts() {
    volatile int word = 17;
    const timespec duration{0, 20'000'000};
    const timespec invalid{0, 1'000'000'000};
    if (Futex(&word, kWait, 18, nullptr, nullptr, 0) != -1 || errno != EAGAIN) return false;
    if (Futex(&word, kWait, 17, &invalid, nullptr, 0) != -1 || errno != EINVAL) return false;
    const auto start = std::chrono::steady_clock::now();
    if (Futex(&word, kWait, 17, &duration, nullptr, 0) != -1 || errno != ETIMEDOUT ||
        std::chrono::steady_clock::now() - start < 20ms) return false;
    for (bool realtime : {false, true}) {
        const timespec deadline = ClockTime(realtime);
        if (Futex(&word, kWaitBitset | (realtime ? kRealtime : 0), 17, &deadline, nullptr, 1) != -1 ||
            errno != ETIMEDOUT) return false;
    }
    return QueuedWaiters(&word) == 0 && Futex(&word, 0, 0, nullptr, nullptr, 0) == -1 && errno == ENOSYS;
}

/// Checks mask selection, counted requeue and wakeup from the destination word.
bool CheckWakeAndRequeue() {
    volatile int source = 0;
    volatile int destination = 0;
    timespec deadline = ClockTime(false);
    deadline.tv_sec += 5;
    std::atomic<unsigned> complete{0};
    auto wait = [&](uint32_t mask) {
        if (Futex(&source, kWaitBitset, 0, &deadline, nullptr, mask) == 0) complete.fetch_or(mask);
    };
    std::thread one(wait, 1);
    std::thread two(wait, 2);
    std::thread three(wait, 4);
    const auto requeue_one = reinterpret_cast<const timespec*>(uintptr_t{1});
    bool passed = AllQueued(&source, 3) &&
        Futex(&source, kWakeBitset, 2, nullptr, nullptr, 2) == 1 &&
        QueuedWaiters(&source) == 2 &&
        Futex(&source, kRequeue, 1, requeue_one, &destination, 0) == 2 &&
        QueuedWaiters(&source) == 0 && QueuedWaiters(&destination) == 1 &&
        Futex(&source, kWake, 1, nullptr, nullptr, 0) == 0 &&
        Futex(&destination, kWake, 2, nullptr, nullptr, 0) == 1;
    one.join();
    two.join();
    three.join();
    return passed && complete == 7;
}
}  // namespace

/// Exercises timeout and wake semantics on native Windows threads.
int main() {
    if (!CheckClocks() || !CheckTimeouts()) {
        std::fputs("wait timeout tests failed\n", stderr);
        return 1;
    }
    if (!CheckWakeAndRequeue()) {
        std::fputs("selective wake and requeue tests failed\n", stderr);
        return 1;
    }
    std::puts("ART private wait adapter PASS");
    return 0;
}
