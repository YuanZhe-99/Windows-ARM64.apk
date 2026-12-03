#include <cerrno>
#include <cstdlib>
#include <cstring>
#include <filesystem>
#include <system_error>

/// Produces an absolute normalized UTF-8 path for the OpenJDK Windows bootstrap layer.
extern "C" int canonicalize(char* input, char* output, int capacity) {
    if (!input || !output || capacity <= 0) { errno = EINVAL; return -1; }
    std::error_code error;
    const auto canonical = std::filesystem::weakly_canonical(std::filesystem::u8path(input), error);
    if (error) { errno = EINVAL; return -1; }
    const std::string path = canonical.u8string();
    if (path.size() >= static_cast<size_t>(capacity)) { errno = ENAMETOOLONG; return -1; }
    std::memcpy(output, path.c_str(), path.size() + 1);
    return 0;
}
