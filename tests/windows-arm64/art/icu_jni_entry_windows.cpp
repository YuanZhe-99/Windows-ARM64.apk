#include "icu_data_windows.h"

#include <jni.h>
#include <cstdlib>
#include <cstdio>

extern "C" jint R84IcuJniOnLoad(JavaVM* vm, void* reserved);
void register_java_lang_Character(JNIEnv* env);

/// Initializes ICU data before the upstream Android JNI registrations run.
extern "C" jint JNI_OnLoad(JavaVM* vm, void* reserved) {
    if (!vm) return JNI_ERR;
    wchar_t* root = nullptr;
    size_t length = 0;
    if (_wdupenv_s(&root, &length, L"ANDROID_I18N_ROOT") != 0 || length <= 1) {
        free(root);
        std::fputs("ICU JNI requires ANDROID_I18N_ROOT\n", stderr);
        return JNI_ERR;
    }
    const std::filesystem::path data = std::filesystem::path(root) / L"etc/icu/icudt70l.dat";
    free(root);
    UErrorCode status = U_ZERO_ERROR;
    if (!InstallIcuData(data, &status)) {
        std::fprintf(stderr, "ICU JNI data: %s\n", u_errorName(status));
        return JNI_ERR;
    }
    const jint version = R84IcuJniOnLoad(vm, reserved);
    if (version == JNI_ERR) return JNI_ERR;
    void* raw = nullptr;
    if (vm->GetEnv(&raw, version) != JNI_OK) return JNI_ERR;
    auto* env = static_cast<JNIEnv*>(raw);
    register_java_lang_Character(env);
    return env->ExceptionCheck() ? JNI_ERR : version;
}
