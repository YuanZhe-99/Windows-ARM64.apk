#include "thread.h"

namespace art {
/// Sets ART's self pointer without modifying the Windows GS base or TEB.
void Thread::InitCpu() {
    tlsPtr_.self = this;
}

/// Leaves host TLS teardown to the Windows thread implementation.
void Thread::CleanupCpu() {}
}
