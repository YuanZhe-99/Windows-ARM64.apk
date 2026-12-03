#include <nativehelper/JNIHelp.h>

namespace {
/// Represents one Android ARM64 constant used by the Java boot classes.
struct Constant { const char* name; jint value; };
constexpr Constant constants[]{
#include "generated_libcore_constants.inc"
};

/// Initializes the Android Java API's constants in the Android ABI domain.
void Init(JNIEnv* env, jclass type) {
    for (const auto& entry : constants) {
        jfieldID field = env->GetStaticFieldID(type, entry.name, "I");
        if (!field) return;
        env->SetStaticIntField(type, field, entry.value);
    }
}
}

/// Registers the r84 OsConstants initializer.
void register_android_system_OsConstants(JNIEnv* env) {
    const JNINativeMethod methods[]{{"initConstants", "()V", reinterpret_cast<void*>(Init)}};
    jniRegisterNativeMethods(env, "android/system/OsConstants", methods, 1);
}
