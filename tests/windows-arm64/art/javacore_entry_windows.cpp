#include "icu_data_windows.h"

#include <windows.h>
#include <jni.h>
#include <string>

extern "C" jint R84JavacoreJniOnLoad(JavaVM*, void*);

/// Loads the pinned ICU data before the r84 libcore native registrations.
extern "C" jint JNI_OnLoad(JavaVM* vm, void* reserved) {
    if (!vm) return JNI_ERR;
    const DWORD needed = GetEnvironmentVariableW(L"ANDROID_I18N_ROOT", nullptr, 0);
    if (needed <= 1) return JNI_ERR;
    std::wstring directory(needed - 1, L'\0');
    if (GetEnvironmentVariableW(L"ANDROID_I18N_ROOT", directory.data(), needed) != needed - 1) return JNI_ERR;
    UErrorCode status = U_ZERO_ERROR;
    if (!InstallIcuData(std::filesystem::path(directory) / L"etc/icu/icudt70l.dat", &status)) return JNI_ERR;
    return R84JavacoreJniOnLoad(vm, reserved);
}
