#include "icu_data_windows.h"

#include <jni.h>
#include <cstdlib>
#include <memory>

extern "C" jint R84JavacoreJniOnLoad(JavaVM*, void*);

/// Loads the pinned ICU data before the r84 libcore native registrations.
extern "C" jint JNI_OnLoad(JavaVM* vm, void* reserved) {
    if (!vm) return JNI_ERR;
    wchar_t* data = nullptr;
    size_t length = 0;
    if (_wdupenv_s(&data, &length, L"ANDROID_I18N_ROOT") != 0 || length <= 1) {
        free(data);
        return JNI_ERR;
    }
    std::unique_ptr<wchar_t, decltype(&free)> directory(data, free);
    UErrorCode status = U_ZERO_ERROR;
    if (!InstallIcuData(std::filesystem::path(directory.get()) / L"etc/icu/icudt70l.dat", &status)) return JNI_ERR;
    return R84JavacoreJniOnLoad(vm, reserved);
}
