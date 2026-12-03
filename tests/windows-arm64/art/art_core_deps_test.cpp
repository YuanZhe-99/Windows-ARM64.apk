#include <expat.h>
#include <openssl/bn.h>
#include <nativehelper/JNIHelp.h>

#include <cstdio>

/// Checks the pinned native BigInteger and XML dependencies on ARM64 Windows.
int main() {
    BIGNUM* first = BN_new();
    BIGNUM* second = BN_new();
    if (!first || !second) return 1;
    const bool arithmetic = BN_set_word(first, 0x4000) && BN_lshift(second, first, 40) &&
                            BN_num_bits(second) == 55 && BN_rshift(second, second, 40) && BN_cmp(first, second) == 0;
    BN_free(second);
    BN_free(first);
    XML_Parser parser = XML_ParserCreate(nullptr);
    if (!parser) return 1;
    constexpr char xml[] = "<art value='r84'><boot/></art>";
    const bool parsed = XML_Parse(parser, xml, sizeof(xml) - 1, XML_TRUE) == XML_STATUS_OK;
    XML_ParserFree(parser);
    if (!arithmetic || !parsed) return 1;
    std::puts("ART core native dependencies PASS");
    return 0;
}
