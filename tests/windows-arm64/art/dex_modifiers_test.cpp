#include "dex/modifiers.h"

#include <cstdio>

/// Runs a native smoke test of an unmodified r84 libdexfile translation unit.
int main() {
    using namespace art;
    if (PrettyJavaAccessFlags(kAccPublic | kAccFinal | kAccStatic) != "public final static " ||
        PrettyJavaAccessFlags(kAccConstructor) != "") {
        std::fputs("r84 DEX access flag check failed\n", stderr);
        return 1;
    }
    std::puts("r84 DEX access flag check PASS");
    return 0;
}
