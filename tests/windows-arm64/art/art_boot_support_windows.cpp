#include "android-base/file.h"
#include "arch/instruction_set.h"
#include "base/unix_file/fd_file.h"

#include <cstring>
#include <filesystem>
#include <fstream>
#include <ostream>

namespace art {
/// Prints the runtime instruction set using its canonical name.
std::ostream& operator<<(std::ostream& out, InstructionSet isa) {
    return out << GetInstructionSetString(isa);
}
}

namespace android::base {
/// Returns the file name component using Windows and Android path separators.
std::string Basename(const std::string& path) {
    const size_t end = path.find_last_not_of("/\\");
    if (end == path.npos) return path.empty() ? "." : "/";
    const size_t slash = path.find_last_of("/\\", end);
    const size_t start = slash == path.npos ? 0 : slash + 1;
    return path.substr(start, end - start + 1);
}

/// Returns the parent of a Windows or slash-delimited UTF-8 path.
std::string Dirname(const std::string& path) {
    const auto directory = std::filesystem::u8path(path).parent_path();
    return directory.empty() ? "." : directory.u8string();
}

/// Reads a regular file using Windows UTF-16 path resolution.
bool ReadFileToString(const std::string& path, std::string* text, bool follow_symlinks) {
    const auto input = std::filesystem::u8path(path);
    DWORD flags = FILE_FLAG_SEQUENTIAL_SCAN;
    if (!follow_symlinks) flags |= FILE_FLAG_OPEN_REPARSE_POINT;
    HANDLE file = CreateFileW(input.c_str(), GENERIC_READ, FILE_SHARE_READ | FILE_SHARE_WRITE | FILE_SHARE_DELETE,
                             nullptr, OPEN_EXISTING, flags, nullptr);
    if (file == INVALID_HANDLE_VALUE) return false;
    BY_HANDLE_FILE_INFORMATION info{};
    if (!GetFileInformationByHandle(file, &info) || (info.dwFileAttributes & FILE_ATTRIBUTE_DIRECTORY) ||
        (!follow_symlinks && (info.dwFileAttributes & FILE_ATTRIBUTE_REPARSE_POINT))) {
        CloseHandle(file);
        return false;
    }
    std::string result;
    char buffer[8192];
    DWORD count{};
    while (ReadFile(file, buffer, sizeof(buffer), &count, nullptr)) {
        if (!count) {
            CloseHandle(file);
            *text = std::move(result);
            return true;
        }
        result.append(buffer, count);
    }
    CloseHandle(file);
    return false;
}

/// Writes an ART diagnostic to a CRT descriptor, retrying partial writes.
bool WriteStringToFd(const std::string& content, borrowed_fd fd) {
    size_t offset = 0;
    while (offset < content.size()) {
        const auto amount = static_cast<unsigned>(std::min<size_t>(content.size() - offset, 1U << 20));
        const int count = _write(fd.get(), content.data() + offset, amount);
        if (count <= 0) return false;
        offset += static_cast<size_t>(count);
    }
    return true;
}

/// Reads bytes at a 64-bit offset without assuming ownership of the caller's descriptor.
bool ReadFullyAtOffset(borrowed_fd fd, void* data, size_t byte_count, off64_t offset) {
    if (fd.get() < 0 || offset < 0) { errno = EINVAL; return false; }
    const int duplicate = _dup(fd.get());
    if (duplicate < 0) return false;
    // ReopenFile gives the positioned read its own OS file pointer. _dup alone shares it.
    const auto original = reinterpret_cast<HANDLE>(_get_osfhandle(duplicate));
    HANDLE independent = ReOpenFile(original, GENERIC_READ, FILE_SHARE_READ | FILE_SHARE_WRITE | FILE_SHARE_DELETE, 0);
    _close(duplicate);
    if (independent == INVALID_HANDLE_VALUE) { errno = EIO; return false; }
    const int independent_fd = _open_osfhandle(reinterpret_cast<intptr_t>(independent), _O_RDONLY | _O_BINARY);
    if (independent_fd < 0) { CloseHandle(independent); return false; }
    unix_file::FdFile file(independent_fd, /*check_usage=*/false);
    return file.PreadFully(data, byte_count, static_cast<size_t>(offset));
}
}

/// Provides libbase's POSIX strerror ABI for Windows ART diagnostics.
extern "C" int posix_strerror_r(int error, char* buffer, size_t size) {
    return strerror_s(buffer, size, error);
}
