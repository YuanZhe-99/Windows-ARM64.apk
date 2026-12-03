#include "art_tls_windows.h"

#include <cerrno>

namespace art::windows {
int CreateThreadSlot(ThreadSlot* slot, PFLS_CALLBACK_FUNCTION destroy) {
    if (!slot || slot->index != FLS_OUT_OF_INDEXES) return EINVAL;
    slot->index = FlsAlloc(destroy);
    return slot->index == FLS_OUT_OF_INDEXES ? EAGAIN : 0;
}

void* GetThreadSlot(ThreadSlot slot) {
    if (slot.index == FLS_OUT_OF_INDEXES) return nullptr;
    const DWORD saved = GetLastError();
    void* value = FlsGetValue(slot.index);
    SetLastError(saved);
    return value;
}

int SetThreadSlot(ThreadSlot slot, void* value) {
    return slot.index != FLS_OUT_OF_INDEXES && FlsSetValue(slot.index, value) ? 0 : EINVAL;
}

int DeleteThreadSlot(ThreadSlot* slot) {
    if (!slot || slot->index == FLS_OUT_OF_INDEXES || !FlsFree(slot->index)) return EINVAL;
    slot->index = FLS_OUT_OF_INDEXES;
    return 0;
}
}
