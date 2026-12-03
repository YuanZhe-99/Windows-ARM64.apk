#include "entrypoints/runtime_asm_entrypoints.h"

#include <array>
#include <cstdio>

/// Verifies distinct ART entrypoint identities and exposes one refusal to the parent test.
int main(int argc, char**) {
    using namespace art;
    if (argc == 2) art_quick_proxy_invoke_handler();
    if (argc != 1) return 2;
    const std::array markers{GetJniDlsymLookupStub(), GetJniDlsymLookupCriticalStub(), GetQuickImtConflictStub(),
        GetQuickToInterpreterBridge(), GetInvokeObsoleteMethodStub(), GetQuickGenericJniStub(), GetQuickProxyInvokeHandler(),
        GetQuickResolutionStub(), GetQuickDeoptimizationEntryPoint(), GetQuickInstrumentationEntryPoint(),
        GetQuickInstrumentationExitPc()};
    for (size_t i = 0; i < markers.size(); ++i) {
        if (!markers[i]) return 1;
        for (size_t j = 0; j < i; ++j) if (markers[i] == markers[j]) return 1;
    }
    std::puts("Windows switch interpreter quick entry identities PASS");
    return 0;
}
