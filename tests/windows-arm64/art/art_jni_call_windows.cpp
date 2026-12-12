#include "art_jni_call_windows.h"

#include <algorithm>
#include <iterator>
#include <string_view>

namespace art::windows {
static_assert(offsetof(ArtNativeCall, integer) == 0);
static_assert(offsetof(ArtNativeCall, floating) == 64);
static_assert(offsetof(ArtNativeCall, stack) == 128);
static_assert(offsetof(ArtNativeCall, slots) == 2176);

bool PackArtNativeCall(const char* shorty, uint64_t environment, uint64_t receiver,
                       const uint64_t* args, ArtNativeCall* call, bool critical) {
    if (!shorty || !*shorty || !call || (!args && shorty[1])) return false;
    constexpr std::string_view values = "ZBCSIJFDL";
    if ((shorty[0] != 'V' && values.find(shorty[0]) == values.npos) || (critical && shorty[0] == 'L')) return false;
    *call = {};
    size_t gpr = 0;
    if (!critical) {
        call->integer[gpr++] = environment;
        call->integer[gpr++] = receiver;
    }
#ifndef _M_X64
    size_t fpr = 0;
#endif
    size_t units = 0;  // ART validates the implicit instance receiver before this packing step.
    for (const char* type = shorty + 1; *type; ++type, ++args) {
        if (values.find(*type) == values.npos || (critical && *type == 'L')) return false;
        units += *type == 'J' || *type == 'D' ? 2 : 1;
        if (units > 255) return false;
        const auto bits = *type == 'F' ? static_cast<uint32_t>(*args) : *args;
#ifdef _M_X64
        if (gpr < 4) {
            auto* bank = (*type == 'F' || *type == 'D') ? call->floating : call->integer;
            bank[gpr++] = bits;
            continue;
        }
#else
        if (*type == 'F' || *type == 'D') {
            if (fpr < std::size(call->floating)) {
                call->floating[fpr++] = bits;
                continue;
            }
        } else if (gpr < std::size(call->integer)) {
            call->integer[gpr++] = bits;
            continue;
        }
#endif
        call->stack[call->slots++] = bits;
    }
    return true;
}
}
