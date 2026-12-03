#pragma once

#include "art_wait_windows.h"

inline constexpr int FUTEX_WAIT_PRIVATE = art::windows::kWait;
inline constexpr int FUTEX_WAKE_PRIVATE = art::windows::kWake;
inline constexpr int FUTEX_REQUEUE_PRIVATE = art::windows::kRequeue;
inline constexpr int FUTEX_WAIT_BITSET_PRIVATE = art::windows::kWaitBitset;
inline constexpr int FUTEX_WAKE_BITSET_PRIVATE = art::windows::kWakeBitset;
inline constexpr int FUTEX_CLOCK_REALTIME = art::windows::kRealtime;
inline constexpr uint32_t FUTEX_BITSET_MATCH_ANY = UINT32_MAX;
