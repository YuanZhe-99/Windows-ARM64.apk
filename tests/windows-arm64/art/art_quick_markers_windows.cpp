#include "entrypoints/runtime_asm_entrypoints.h"

#include <cstdlib>
#include <cstdio>

namespace art {
union JValue;
namespace {
/// Terminates an unexpected transition into the unsupported managed machine-code ABI.
[[noreturn]] void RejectQuick(const char* name) {
    std::fprintf(stderr, "ART_WINDOWS_UNSUPPORTED_QUICK_ENTRY %s\n", name);
    std::fflush(stderr);
    std::_Exit(70);
}
}

// ClassLinker and Instrumentation compare these addresses. Keep each symbol distinct.
#define ART_QUICK_MARKER(result, name, ...) \
    extern "C" result name(__VA_ARGS__) { RejectQuick(#name); }

ART_QUICK_MARKER(void*, art_jni_dlsym_lookup_stub, JNIEnv*, jobject)
ART_QUICK_MARKER(void*, art_jni_dlsym_lookup_critical_stub, JNIEnv*, jobject)
ART_QUICK_MARKER(void, art_quick_imt_conflict_trampoline, ArtMethod*)
ART_QUICK_MARKER(void, art_quick_to_interpreter_bridge, ArtMethod*)
ART_QUICK_MARKER(void, art_invoke_obsolete_method_stub, ArtMethod*)
ART_QUICK_MARKER(void, art_quick_generic_jni_trampoline, ArtMethod*)
ART_QUICK_MARKER(void, art_quick_proxy_invoke_handler)
ART_QUICK_MARKER(void, art_quick_resolution_trampoline, ArtMethod*)
ART_QUICK_MARKER(void, art_quick_deoptimize)
ART_QUICK_MARKER(void, art_quick_instrumentation_entry, void*)
ART_QUICK_MARKER(void, art_quick_instrumentation_exit)
ART_QUICK_MARKER(void, art_quick_deoptimize_from_compiled_code, DeoptimizationKind)
ART_QUICK_MARKER(void, art_quick_do_long_jump, uint64_t*, uint64_t*)
ART_QUICK_MARKER(void, art_quick_osr_stub, void**, size_t, const uint8_t*, JValue*, const char*, Thread*)

#undef ART_QUICK_MARKER
}
