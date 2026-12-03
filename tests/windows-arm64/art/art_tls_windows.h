#pragma once

#include <windows.h>

namespace art::windows {
/// Holds one ART process-local thread slot and an optional thread-exit callback.
struct ThreadSlot { DWORD index = FLS_OUT_OF_INDEXES; };

/// Allocates a slot with the destructor contract needed by ART thread attachment.
int CreateThreadSlot(ThreadSlot* slot, PFLS_CALLBACK_FUNCTION destroy);
/// Reads the calling thread's value without changing the last Windows error.
void* GetThreadSlot(ThreadSlot slot);
/// Updates the current thread's slot value.
int SetThreadSlot(ThreadSlot slot, void* value);
/// Releases a slot after its participating threads have exited or detached.
int DeleteThreadSlot(ThreadSlot* slot);
}
