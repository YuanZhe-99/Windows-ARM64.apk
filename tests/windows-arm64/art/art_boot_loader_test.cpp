#include "base/mem_map.h"
#include "android-base/file.h"
#include "dex/art_dex_file_loader.h"
#include "dex/dex_file.h"

#include <cstdio>
#include <filesystem>
#include <memory>
#include <string>
#include <vector>
#include <fcntl.h>
#include <share.h>

namespace {
/// Loads the complete boot class path from files through ART's runtime-facing DEX entry.
bool OpenBootFiles(const std::filesystem::path& directory) {
    constexpr const char* jars[]{"art/javalib/core-oj.jar", "art/javalib/core-libart.jar", "art/javalib/okhttp.jar",
        "art/javalib/bouncycastle.jar", "art/javalib/apache-xml.jar", "i18n/javalib/core-icu4j.jar",
        "conscrypt/javalib/conscrypt.jar"};
    art::ArtDexFileLoader loader;
    size_t class_count = 0;
    for (const char* jar : jars) {
        const auto input = directory / "apex" / (std::string("com.android.") + jar);
        const std::string path = input.u8string();
        int fd = -1;
        if (_wsopen_s(&fd, input.c_str(), _O_RDONLY | _O_BINARY, _SH_DENYNO, 0) != 0) return false;
        char header[2]{};
        bool read = _lseeki64(fd, 1, SEEK_SET) == 1 && android::base::ReadFullyAtOffset(fd, header, sizeof(header), 0) &&
                    _lseeki64(fd, 0, SEEK_CUR) == 1 && header[0] == 'P' && header[1] == 'K';
        _close(fd);
        if (!read) return false;
        std::vector<std::unique_ptr<const art::DexFile>> files;
        std::string error;
        if (!loader.Open(path.c_str(), path, true, true, &error, &files) || files.empty()) {
            std::fprintf(stderr, "%s: %s\n", jar, error.c_str());
            return false;
        }
        for (const auto& dex : files) class_count += dex->NumClassDefs();
    }
    std::printf("ART boot file loader verified %zu classes\n", class_count);
    return class_count == 8490;
}
}

/// Runs the native boot loader with the public r84-compatible input candidate.
int wmain(int argc, wchar_t** argv) {
    if (argc != 2) return 2;
    art::MemMap::Init();
    const bool passed = OpenBootFiles(argv[1]);
    art::MemMap::Shutdown();
    return passed ? 0 : 1;
}
