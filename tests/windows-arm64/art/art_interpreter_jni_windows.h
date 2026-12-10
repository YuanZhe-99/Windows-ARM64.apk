#pragma once

#include "art_jni_call_windows.h"
#include "art_guest_callbacks.h"

#include "art_method-inl.h"
#include "class_linker-inl.h"
#include "jni/java_vm_ext.h"
#include "jvalue-inl.h"
#include "mirror/object-inl.h"
#include "scoped_thread_state_change-inl.h"
#include "thread-inl.h"

#include <cstring>
#include <string>
#include <string_view>

namespace art::interpreter {

/// Invokes a PE JNI method through an ART shadow frame with rooted arguments and normal JNI state.
inline void InterpreterJniWindows(Thread* self, ArtMethod* method, std::string_view shorty,
                                  ObjPtr<mirror::Object> receiver, uint32_t* words, JValue* output)
    REQUIRES_SHARED(Locks::mutator_lock_) {
    const bool critical = method->IsCriticalNative();
    if (critical && (!method->IsStatic() || method->IsSynchronized() || shorty.find('L') != shorty.npos)) {
        self->ThrowNewException("Ljava/lang/UnsatisfiedLinkError;", "Unsupported Windows critical native signature");
        return;
    }
    ScopedObjectAccessUnchecked soa(self);
    ScopedJniEnvLocalRefState locals(soa.Env());
    jobject instance = critical ? nullptr : soa.AddLocalReference<jobject>(method->IsStatic()
        ? ObjPtr<mirror::Object>(method->GetDeclaringClass()) : receiver);
    uint64_t values[255];
    if (self->IsExceptionPending()) return;
    if (shorty.empty() || shorty.size() > 256) {
        self->ThrowNewException("Ljava/lang/UnsatisfiedLinkError;", "Invalid Windows JNI descriptor length");
        return;
    }
    for (size_t i = 1; i < shorty.size(); ++i) {
        const char type = shorty[i];
        const uint32_t low = *words++;
        if (type == 'L') {
            values[i - 1] = reinterpret_cast<uintptr_t>(soa.AddLocalReference<jobject>(
                DecodeHeapReference<mirror::Object>(low)));
        } else if (type == 'D' || type == 'J') {
            values[i - 1] = low | (uint64_t{*words++} << 32);
        } else {
            values[i - 1] = low;
        }
    }
    if (self->IsExceptionPending()) return;

    ClassLinker* linker = Runtime::Current()->GetClassLinker();
    const void* entry = linker->GetRegisteredNative(self, method);
    if (!entry && art_windows_guest_bind && !critical) {
        ScopedLocalRef<jclass> type(soa.Env(), soa.AddLocalReference<jclass>(method->GetDeclaringClass()));
        ScopedLocalRef<jobject> loader(soa.Env(), soa.AddLocalReference<jobject>(method->GetDeclaringClass()->GetClassLoader()));
        if (self->IsExceptionPending()) return;
        if (loader.get()) {
            ScopedThreadStateChange native(self, ThreadState::kNative);
            art_windows_guest_bind(soa.Env(), loader.get(), type.get());
        }
        if (self->IsExceptionPending()) return;
        entry = linker->GetRegisteredNative(self, method);
    }
    if (!entry) {
        std::string diagnostic;
        entry = soa.Env()->GetVm()->FindCodeForNativeMethod(method, &diagnostic, /*can_suspend=*/true);
        if (!entry) {
            self->ThrowNewException("Ljava/lang/UnsatisfiedLinkError;", diagnostic.c_str());
            return;
        }
        entry = linker->RegisterNative(self, method, entry);
    }
    windows::ArtNativeCall call;
    windows::ArtNativeResult result{};
    if (!entry || !windows::PackArtNativeCall(shorty.data(), reinterpret_cast<uintptr_t>(soa.Env()),
        reinterpret_cast<uintptr_t>(instance), values, &call, critical)) {
        self->ThrowNewException("Ljava/lang/UnsatisfiedLinkError;", "Unsupported Windows JNI signature");
        return;
    }
    const bool locked = method->IsSynchronized();
    if (locked) {
        soa.Decode<mirror::Object>(instance)->MonitorEnter(self);
        if (self->IsExceptionPending()) return;
    }
    const auto function = reinterpret_cast<void (*)()>(const_cast<void*>(entry));
    bool invoked;
    if (critical || method->IsFastNative()) {
        invoked = windows::ArtCallWindows(function, &call, &result);
    } else {
        ScopedThreadStateChange native(self, ThreadState::kNative);
        invoked = windows::ArtCallWindows(function, &call, &result);
    }
    if (locked) soa.Decode<mirror::Object>(instance)->MonitorExit(self);
    if (self->IsExceptionPending()) return;
    if (!invoked) {
        self->ThrowNewException("Ljava/lang/UnsatisfiedLinkError;", "Windows JNI frame rejected");
        return;
    }
    if (!output) return;
    switch (shorty[0]) {
        case 'L': output->SetL(soa.Decode<mirror::Object>(reinterpret_cast<jobject>(result.integer))); break;
        case 'J': output->SetJ(static_cast<jlong>(result.integer)); break;
        case 'I': output->SetI(static_cast<jint>(result.integer)); break;
        case 'Z': output->SetZ(static_cast<jboolean>(result.integer)); break;
        case 'B': output->SetB(static_cast<jbyte>(result.integer)); break;
        case 'C': output->SetC(static_cast<jchar>(result.integer)); break;
        case 'S': output->SetS(static_cast<jshort>(result.integer)); break;
        case 'D': {
            double value;
            std::memcpy(&value, &result.floating, sizeof(value));
            output->SetD(value);
            break;
        }
        case 'F': {
            const auto bits = static_cast<uint32_t>(result.floating);
            float value;
            std::memcpy(&value, &bits, sizeof(value));
            output->SetF(value);
            break;
        }
        case 'V': break;
    }
}
}
