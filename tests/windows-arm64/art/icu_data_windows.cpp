#include "icu_data_windows.h"

#include <unicode/udata.h>

#include <cstddef>
#include <fstream>
#include <mutex>
#include <vector>

bool InstallIcuData(const std::filesystem::path& path, UErrorCode* status) {
    static std::mutex lock;
    static std::vector<std::max_align_t> storage;
    std::lock_guard hold(lock);
    if (!storage.empty()) return U_SUCCESS(*status);
    std::ifstream file(path, std::ios::binary | std::ios::ate);
    const auto size = file.tellg();
    if (size <= 0 || size > 64 * 1024 * 1024) {
        *status = U_FILE_ACCESS_ERROR;
        return false;
    }
    std::vector<std::max_align_t> data((static_cast<size_t>(size) + sizeof(std::max_align_t) - 1) / sizeof(std::max_align_t));
    file.seekg(0);
    if (!file.read(reinterpret_cast<char*>(data.data()), size)) {
        *status = U_FILE_ACCESS_ERROR;
        return false;
    }
    udata_setCommonData(data.data(), status);
    if (U_FAILURE(*status)) return false;
    storage.swap(data);
    return true;
}
