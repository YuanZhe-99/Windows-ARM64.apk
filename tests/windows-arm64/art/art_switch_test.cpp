#include <windows.h>

#include <cstdint>
#include <cstdio>

/// Supplies a test context with the ABI layout of the ART wrapper's first pointer.
struct SwitchContext {
    unsigned count;
    const uint16_t* observed_dex_pc;
};
extern "C" void ExecuteSwitchImplAsm(SwitchContext*, void*, const uint16_t*);

namespace {
constexpr DWORD kTestFault = 0xE0415255;

/// Records a normal switch interpreter callback.
void Count(SwitchContext* context) {
    uintptr_t dex_pc;
#ifdef _M_X64
    asm volatile("movq %%rbx, %0" : "=r"(dex_pc));
#else
    asm volatile("mov %0, x19" : "=r"(dex_pc));
#endif
    context->observed_dex_pc = reinterpret_cast<const uint16_t*>(dex_pc);
    ++context->count;
}

/// Triggers the native exception dispatcher while the switch frame is active.
void Fault(SwitchContext* context) {
    ++context->count;
    RaiseException(kTestFault, 0, 0, nullptr);
}

/// Calls the switch callback underneath an SEH handler.
bool TestUnwind(SwitchContext* context, const uint16_t* dex_pc) {
    __try {
        ExecuteSwitchImplAsm(context, reinterpret_cast<void*>(&Fault), dex_pc);
    } __except (GetExceptionCode() == kTestFault ? EXCEPTION_EXECUTE_HANDLER : EXCEPTION_CONTINUE_SEARCH) {
        return true;
    }
    return false;
}
}

/// Validates normal return, CFG and SEH unwinding through the Windows switch frame.
int main() {
    PROCESS_MITIGATION_CONTROL_FLOW_GUARD_POLICY cfg{};
    if (!GetProcessMitigationPolicy(GetCurrentProcess(), ProcessControlFlowGuardPolicy, &cfg, sizeof(cfg)) ||
        !cfg.EnableControlFlowGuard) return 1;
    DWORD64 base{};
    if (!RtlLookupFunctionEntry(reinterpret_cast<uintptr_t>(&ExecuteSwitchImplAsm), &base, nullptr)) return 1;
    const uint16_t dex[]{0x000E};
    SwitchContext context{};
    ExecuteSwitchImplAsm(&context, reinterpret_cast<void*>(&Count), dex);
    if (context.count != 1 || context.observed_dex_pc != dex || !TestUnwind(&context, dex) || context.count != 2) return 1;
    std::puts("ART switch frame normal return, CFG and SEH PASS");
    return 0;
}
