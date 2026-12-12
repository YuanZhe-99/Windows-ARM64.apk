#include <jni.h>
#include <windows.h>
#include <cstdint>

/// Checks mixed JNI values after both ARM64 argument register banks spill.
extern "C" JNIEXPORT jlong JNICALL ArtAbiMixed(
    JNIEnv* env, jclass klass,
    jint a, jdouble x, jbyte b, jfloat y, jshort c, jdouble z, jchar d, jfloat w,
    jlong e, jdouble p, jboolean f, jfloat q, jint g, jdouble r, jlong h, jfloat s,
    jint i, jdouble t) {
    if (env || klass || a != -1 || b != -2 || c != -3 || d != 0xFEED || e != 0x123456789ABLL ||
        f != JNI_TRUE || g != -7 || h != -0x23456789ABCLL || i != -9 ||
        x != 0.125 || y != 0.25f || z != 0.5 || w != 1.0f || p != 2.0 ||
        q != 4.0f || r != 8.0 || s != 16.0f || t != 32.0) return 0;
    return 0x76543210FEDCBALL;
}

/// Returns a scalar through the Windows ARM64 floating-point result register.
extern "C" JNIEXPORT jdouble JNICALL ArtAbiFloat(JNIEnv*, jclass, jfloat value, jdouble other) {
    return value * other;
}

/// Exercises a critical native with no JNIEnv or receiver arguments.
extern "C" JNIEXPORT jlong JNICALL ArtAbiCritical(jint first, jdouble middle, jlong last) {
    return first == -7 && middle == 2.5 ? last : 0;
}

/// Records return PCs by walking Windows unwind tables from inside the DLL.
extern "C" JNIEXPORT jint JNICALL ArtAbiCapture(JNIEnv*, jclass, jlong buffer, jint capacity) {
    auto* frames = reinterpret_cast<void**>(static_cast<uintptr_t>(buffer));
    CONTEXT context{};
    RtlCaptureContext(&context);
#ifdef _M_X64
    const auto& pc = context.Rip;
    constexpr unsigned returnBias = 1;
#else
    const auto& pc = context.Pc;
    constexpr unsigned returnBias = 4;
#endif
    jint count = 0;
    while (count < capacity && pc) {
        ULONG_PTR base{};
        const ULONG_PTR control = pc - (count ? returnBias : 0);
        auto* entry = RtlLookupFunctionEntry(control, &base, nullptr);
        if (!entry) break;
        frames[count++] = reinterpret_cast<void*>(pc);
        void* handler{};
        ULONG_PTR frame{};
        const auto old_pc = pc;
        RtlVirtualUnwind(UNW_FLAG_NHANDLER, base, control, entry, &context, &handler, &frame, nullptr);
        if (pc == old_pc) break;
    }
    return count;
}

/// Enters the Windows exception dispatcher from a native method fixture.
extern "C" JNIEXPORT void JNICALL ArtAbiRaise(JNIEnv*, jclass) {
    RaiseException(0xE0415254, 0, 0, nullptr);
}
