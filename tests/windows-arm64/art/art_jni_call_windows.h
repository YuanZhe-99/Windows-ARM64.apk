#pragma once

#include <cstddef>
#include <cstdint>

namespace art::windows {
/// Encodes fixed-prototype Windows ARM64 or Win64 register and stack arguments.
struct ArtNativeCall {
    uint64_t integer[8]{};
    uint64_t floating[8]{};
    uint64_t stack[256]{};
    size_t slots{};
};

/// Captures the integer and floating-point result banks of a native call.
struct ArtNativeResult { uint64_t integer; uint64_t floating; };

/// Packs a regular or critical native shorty and the raw bits into the host ABI frame.
/// The argument array contains one entry per shorty parameter, excluding JNIEnv and receiver.
bool PackArtNativeCall(const char* shorty, uint64_t environment, uint64_t receiver,
                       const uint64_t* args, ArtNativeCall* call, bool critical = false);

/// Invokes a prepared fixed-prototype PE entry through a frame with Windows unwind information.
extern "C" bool ArtCallWindows(void (*entry)(), const ArtNativeCall* call, ArtNativeResult* result);
}
