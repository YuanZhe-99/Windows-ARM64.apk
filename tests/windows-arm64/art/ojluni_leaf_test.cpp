#include <jni.h>

#include <cstdint>
#include <cstdio>

extern "C" jint Java_java_util_zip_Adler32_update(JNIEnv*, jclass, jint, jint);
extern "C" jint ZIP_CRC32(jint, const jbyte*, jint);
extern "C" jfloat Float_intBitsToFloat(JNIEnv*, jclass, jint);
extern "C" jint Float_floatToRawIntBits(JNIEnv*, jclass, jfloat);
extern "C" jdouble Double_longBitsToDouble(JNIEnv*, jclass, jlong);
extern "C" jlong Double_doubleToRawLongBits(JNIEnv*, jclass, jdouble);

/// Checks unchanged r84 OpenJDK leaf natives with known CRC, Adler and NaN payloads.
int main() {
    constexpr jbyte data[]{'1', '2', '3', '4', '5', '6', '7', '8', '9'};
    jint adler = 1;
    for (jbyte value : data) adler = Java_java_util_zip_Adler32_update(nullptr, nullptr, adler, value);
    auto crc = static_cast<uint32_t>(ZIP_CRC32(0, data, sizeof(data)));
    constexpr jint float_bits = 0x7FC01234;
    constexpr jlong double_bits = 0x7FF80123456789ABLL;
    const auto f = Float_intBitsToFloat(nullptr, nullptr, float_bits);
    const auto d = Double_longBitsToDouble(nullptr, nullptr, double_bits);
    if (crc != 0xCBF43926 || adler != 0x091E01DE || Float_floatToRawIntBits(nullptr, nullptr, f) != float_bits ||
        Double_doubleToRawLongBits(nullptr, nullptr, d) != double_bits) return 1;
    std::puts("OpenJDK r84 ARM64 leaf JNI natives PASS");
    return 0;
}
