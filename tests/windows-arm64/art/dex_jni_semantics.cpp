#include <jni.h>

/// Verifies mixed JNI arguments and JNI reference identity across a Java GC request.
extern "C" JNIEXPORT jlong JNICALL Java_DexJniSemantics_mixed(
    JNIEnv* env, jclass type, jint first, jlong second, jdouble third, jfloat fourth) {
    if (first != -7 || second != 0x100000004LL || third != -2.5 || fourth != 1.25f) {
        env->FatalError("DexJniSemantics received incorrect native arguments");
        return 0;
    }
    jmethodID collect = env->GetStaticMethodID(type, "collect", "()V");
    if (!collect) return 0;
    if (env->PushLocalFrame(4) != JNI_OK) return 0;
    jbyteArray local = env->NewByteArray(1);
    if (!local) return 0;
    jobject strong = env->NewGlobalRef(local);
    if (!strong) return 0;
    jweak weak = env->NewWeakGlobalRef(local);
    if (!weak) {
        env->DeleteGlobalRef(strong);
        return 0;
    }
    const jbyte expected = 42;
    env->SetByteArrayRegion(local, 0, 1, &expected);
    jobject promoted = env->PopLocalFrame(local);
    if (!promoted) {
        env->DeleteWeakGlobalRef(weak);
        env->DeleteGlobalRef(strong);
        return 0;
    }
    env->CallStaticVoidMethod(type, collect);
    if (env->ExceptionCheck()) {
        env->DeleteWeakGlobalRef(weak);
        env->DeleteGlobalRef(strong);
        return 0;
    }
    jbyte actual = 0;
    env->GetByteArrayRegion(static_cast<jbyteArray>(strong), 0, 1, &actual);
    if (env->ExceptionCheck()) {
        env->DeleteWeakGlobalRef(weak);
        env->DeleteGlobalRef(strong);
        env->DeleteLocalRef(promoted);
        return 0;
    }
    if (!env->IsSameObject(promoted, strong) || !env->IsSameObject(strong, weak) ||
        actual != expected) {
        env->FatalError("DexJniSemantics lost reference identity or content after GC");
        return 0;
    }
    env->DeleteWeakGlobalRef(weak);
    env->DeleteGlobalRef(strong);
    env->DeleteLocalRef(promoted);

    jmethodID callback = env->GetStaticMethodID(type, "callback", "(I)I");
    if (!callback) return 0;
    const jint result = env->CallStaticIntMethod(type, callback, first);
    return second + result;
}
