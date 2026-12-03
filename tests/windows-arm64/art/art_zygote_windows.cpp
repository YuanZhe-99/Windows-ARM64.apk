#include "native/dalvik_system_ZygoteHooks.h"

#include <nativehelper/JNIHelp.h>

namespace art {
namespace {
/// Preserves the Java native registration contract and refuses Android process lifecycle calls.
void Reject(JNIEnv* env) {
    jniThrowException(env, "java/lang/UnsupportedOperationException", "Windows ART does not support Android zygote operations");
}

/// Rejects a zygote fork request.
jlong PreFork(JNIEnv* env, jclass) { Reject(env); return 0; }
/// Rejects an Android process transition.
void Transition(JNIEnv* env, jclass) { Reject(env); }
/// Rejects Android system-server startup.
void SystemServer(JNIEnv* env, jclass, jint) { Reject(env); }
/// Rejects Android post-fork initialization.
void Child(JNIEnv* env, jclass, jlong, jint, jboolean, jboolean, jstring) { Reject(env); }
/// Rejects a zygote-only suspension query.
jboolean Suspend(JNIEnv* env, jclass) { Reject(env); return JNI_FALSE; }
}

/// Registers the actual r84 class methods with explicit Windows behavior.
void register_dalvik_system_ZygoteHooks(JNIEnv* env) {
    const JNINativeMethod methods[]{
        {"nativePreFork", "()J", reinterpret_cast<void*>(&PreFork)},
        {"nativePostZygoteFork", "()V", reinterpret_cast<void*>(&Transition)},
        {"nativePostForkSystemServer", "(I)V", reinterpret_cast<void*>(&SystemServer)},
        {"nativePostForkChild", "(JIZZLjava/lang/String;)V", reinterpret_cast<void*>(&Child)},
        {"nativeZygoteLongSuspendOk", "()Z", reinterpret_cast<void*>(&Suspend)},
        {"startZygoteNoThreadCreation", "()V", reinterpret_cast<void*>(&Transition)},
        {"stopZygoteNoThreadCreation", "()V", reinterpret_cast<void*>(&Transition)},
    };
    jniRegisterNativeMethods(env, "dalvik/system/ZygoteHooks", methods, sizeof(methods) / sizeof(methods[0]));
}
}
