#include <unicode/ucol.h>
#include <unicode/udata.h>
#include <unicode/uversion.h>

#include "icu_data_windows.h"

#include <cstdio>

/// Boots the pinned ICU library from the extracted Android data and performs collation.
int wmain(int argc, wchar_t** argv) {
    if (argc != 2) return 2;
    UErrorCode status = U_ZERO_ERROR;
    if (!InstallIcuData(argv[1], &status)) {
        std::fprintf(stderr, "ICU data: %s\n", u_errorName(status));
        return 1;
    }
    auto* collator = ucol_open("sv_SE", &status);
    if (U_FAILURE(status) || !collator) {
        std::fprintf(stderr, "ICU bootstrap: %s\n", u_errorName(status));
        return 1;
    }
    const UChar plain[]{0x7A};
    const UChar umlaut[]{0xE4};
    const bool passed = ucol_strcoll(collator, plain, 1, umlaut, 1) == UCOL_LESS;
    ucol_close(collator);
    UVersionInfo version{};
    u_getVersion(version);
    if (!passed || version[0] != 70) return 1;
    std::printf("ICU %u.%u loaded SDK data and sorted Swedish collation\n", version[0], version[1]);
    return 0;
}
