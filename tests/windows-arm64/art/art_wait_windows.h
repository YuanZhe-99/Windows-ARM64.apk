#pragma once

#include <cstddef>
#include <cstdint>
#include <ctime>

namespace art::windows {
// ART uses these values for its private native synchronization protocol.
inline constexpr int kWait = 128;
inline constexpr int kWake = 129;
inline constexpr int kRequeue = 131;
inline constexpr int kWaitBitset = 137;
inline constexpr int kWakeBitset = 138;
inline constexpr int kRealtime = 256;

/// Returns a realtime or monotonic sample in the wait adapter's clock domain.
timespec ClockTime(bool realtime);

/// Implements ART's private waits, counted wakeups and requeue operation.
int Futex(volatile int* address, int operation, int value, const timespec* timeout,
          volatile int* destination, uint32_t mask);

#ifdef ART_WINDOWS_WAIT_TESTING
/// Returns the number of enqueued waits for deterministic host tests.
size_t QueuedWaiters(volatile int* address);
#endif
}
