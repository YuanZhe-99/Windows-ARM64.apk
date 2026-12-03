#pragma once

#include <unicode/utypes.h>

#include <filesystem>

/// Installs the verified ICU common-data file for this process's VM lifetime.
bool InstallIcuData(const std::filesystem::path& file, UErrorCode* status);
