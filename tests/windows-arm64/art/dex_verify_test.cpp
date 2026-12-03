#include "dex/dex_file.h"
#include "dex/dex_file_loader.h"
#include "ziparchive/zip_archive.h"

#include <cstdio>
#include <filesystem>
#include <fstream>
#include <iterator>
#include <string>
#include <vector>

namespace {
/// Opens each fingerprinted SDK boot JAR with r84's multi-DEX verifier.
bool VerifyBootClassPath(const std::filesystem::path& root) {
    const char* jars[]{"art/javalib/core-oj.jar", "art/javalib/core-libart.jar", "art/javalib/okhttp.jar",
        "art/javalib/bouncycastle.jar", "art/javalib/apache-xml.jar", "i18n/javalib/core-icu4j.jar",
        "conscrypt/javalib/conscrypt.jar"};
    art::DexFileLoader loader;
    for (const char* jar : jars) {
        std::ifstream source(root / "apex" / (std::string("com.android.") + jar), std::ios::binary);
        const std::vector<uint8_t> bytes((std::istreambuf_iterator<char>(source)), {});
        std::string error;
        art::DexFileLoaderErrorCode code{};
        std::vector<std::unique_ptr<const art::DexFile>> dex_files;
        if (bytes.size() < 4 || !loader.OpenAll(bytes.data(), bytes.size(), jar, true, true, &code, &error, &dex_files) ||
            dex_files.empty() || code != art::DexFileLoaderErrorCode::kEntryNotFound) {
            std::fprintf(stderr, "%s: %s\n", jar, error.c_str());
            return false;
        }
        const auto path = (root / "apex" / (std::string("com.android.") + jar)).u8string();
        ZipArchiveHandle archive{};
        if (OpenArchive(path.c_str(), &archive) != 0) return false;
        ZipEntry entry{};
        const bool found = GetFileDescriptor(archive) == -1 && FindEntry(archive, "classes.dex", &entry) == 0;
        std::vector<uint8_t> from_file(found ? entry.uncompressed_length : 0);
        const bool same = found && ExtractToMemory(archive, &entry, from_file.data(), from_file.size()) == 0 &&
                          from_file.size() == dex_files[0]->Size() &&
                          std::equal(from_file.begin(), from_file.end(), dex_files[0]->Begin());
        CloseArchive(archive);
        if (!same) return false;
        size_t classes = 0;
        for (const auto& dex : dex_files) classes += dex->NumClassDefs();
        std::printf("%s: %zu DEX files, %zu classes\n", jar, dex_files.size(), classes);
    }
    return true;
}
}

/// Requires the upstream verifier to accept a real DEX and reject its bad checksum.
int wmain(int argc, wchar_t** argv) {
    if (argc != 2 && argc != 3) return 2;
    std::ifstream source(std::filesystem::path(argv[1]), std::ios::binary);
    const std::vector<uint8_t> bytes((std::istreambuf_iterator<char>(source)), {});
    if (bytes.size() < sizeof(art::DexFile::Header)) return 1;
    std::string error;
    auto dex = art::DexFileLoader::Open("E0Probe.dex", 0, std::vector(bytes), nullptr, true, true, &error);
    if (!dex || dex->NumClassDefs() == 0) {
        std::fprintf(stderr, "r84 DEX verification failed: %s\n", error.c_str());
        return 1;
    }
    std::printf("r84 verified E0 DEX classes=%u\n", dex->NumClassDefs());
    auto altered = bytes;
    altered[offsetof(art::DexFile::Header, checksum_)] ^= 1;
    error.clear();
    if (art::DexFileLoader::Open("bad-checksum.dex", 0, std::move(altered), nullptr, true, true, &error) ||
        error.find("checksum") == std::string::npos) return 1;
    std::puts("r84 verifier refused the modified checksum");
    return argc == 2 || VerifyBootClassPath(argv[2]) ? 0 : 1;
}
