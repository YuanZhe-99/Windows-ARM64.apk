#include <jni.h>
#include <initializer_list>
#include <chrono>

/// Provides the monotonic clock used by the translated System.nanoTime native.
extern "C" long long art_windows_monotonic_nanoseconds() {
    return std::chrono::duration_cast<std::chrono::nanoseconds>(
        std::chrono::steady_clock::now().time_since_epoch()).count();
}

extern "C" {
void register_java_lang_Float(JNIEnv*);
void register_java_lang_Double(JNIEnv*);
void register_java_lang_Math(JNIEnv*);
void register_java_lang_System(JNIEnv*);
void register_java_lang_Runtime(JNIEnv*);
void register_java_io_FileDescriptor(JNIEnv*);
void register_java_util_zip_Adler32(JNIEnv*);
void register_java_util_zip_CRC32(JNIEnv*);
void register_java_util_zip_ZipFile(JNIEnv*);
void register_java_util_zip_Inflater(JNIEnv*);
}

void register_jdk_internal_misc_VM(JNIEnv*);
void register_java_io_UnixFileSystem(JNIEnv*);
void register_java_io_FileInputStream(JNIEnv*);
void register_winart_nio_mapping(JNIEnv*);

/// Installs the implemented subset of r84 OpenJDK natives for the Windows startup experiment.
extern "C" jint JNI_OnLoad(JavaVM* vm, void*) {
    void* raw = nullptr;
    if (!vm || vm->GetEnv(&raw, JNI_VERSION_1_6) != JNI_OK || !raw) return JNI_ERR;
    auto* env = static_cast<JNIEnv*>(raw);
    if (env->PushLocalFrame(64) < 0) return JNI_ERR;
    const auto registrations = {register_java_lang_Float, register_java_lang_Double, register_java_lang_Math,
        register_java_lang_System, register_java_lang_Runtime, register_java_io_FileDescriptor,
        register_java_util_zip_Adler32, register_java_util_zip_CRC32, register_java_util_zip_ZipFile,
        register_java_util_zip_Inflater, register_jdk_internal_misc_VM,
        register_java_io_UnixFileSystem, register_java_io_FileInputStream, register_winart_nio_mapping};
    for (auto register_natives : registrations) {
        register_natives(env);
        if (env->ExceptionCheck()) {
            env->PopLocalFrame(nullptr);
            return JNI_ERR;
        }
    }
    env->PopLocalFrame(nullptr);
    return JNI_VERSION_1_6;
}
