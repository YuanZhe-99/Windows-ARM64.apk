#pragma once

#include <windows.h>
#include <cstddef>
#include <cstdint>
#include <mutex>

#if (!defined(_M_ARM64) && !defined(_M_X64)) || defined(_M_ARM64EC)
#error The heap window requires Windows ARM64 or x64.
#endif

/// Owns the reserved address range for one base-relative ART heap.
/// Offsets are page-aligned and the first page is permanently inaccessible.
class HeapWindow {
public:
    static constexpr SIZE_T kSize = 1ULL << 32;
    static constexpr std::uintptr_t kPreferredBase = 0x7000000000ULL;

    /// Reserves the requested window without overwriting any existing mapping.
    HeapWindow() {
        SYSTEM_INFO info{};
        GetNativeSystemInfo(&info);
        page_ = info.dwPageSize;
        base_ = static_cast<std::byte*>(VirtualAlloc(reinterpret_cast<void*>(kPreferredBase),
                                                      kSize, MEM_RESERVE, PAGE_NOACCESS));
    }

    /// Releases the reservation and every page still committed in it.
    ~HeapWindow() {
        if (base_) VirtualFree(base_, 0, MEM_RELEASE);
    }

    HeapWindow(const HeapWindow&) = delete;
    HeapWindow& operator=(const HeapWindow&) = delete;

    /// Returns the reserved base, or null if the requested address was occupied.
    std::byte* Base() const { return base_; }

    /// Returns the Windows commit and protection granularity.
    SIZE_T PageSize() const { return page_; }

    /// Commits previously uncommitted pages with read/write protection.
    std::byte* Commit(SIZE_T offset, SIZE_T length) {
        std::lock_guard lock(mutex_);
        if (!HasState(offset, length, MEM_RESERVE)) return nullptr;
        return static_cast<std::byte*>(VirtualAlloc(Address(offset), length, MEM_COMMIT, PAGE_READWRITE));
    }

    /// Changes the protection of committed pages without allowing execution.
    bool Protect(SIZE_T offset, SIZE_T length, DWORD protection) {
        std::lock_guard lock(mutex_);
        if (protection != PAGE_NOACCESS && protection != PAGE_READONLY && protection != PAGE_READWRITE) {
            return false;
        }
        DWORD previous{};
        return HasState(offset, length, MEM_COMMIT) &&
               VirtualProtect(Address(offset), length, protection, &previous);
    }

    /// Decommits pages while retaining their reservation for reuse.
    bool Decommit(SIZE_T offset, SIZE_T length) {
        std::lock_guard lock(mutex_);
        return HasState(offset, length, MEM_COMMIT) &&
               VirtualFree(Address(offset), length, MEM_DECOMMIT);
    }

private:
    /// Converts a validated offset within the Windows reservation into an address.
    void* Address(SIZE_T offset) const {
        return reinterpret_cast<void*>(reinterpret_cast<std::uintptr_t>(base_) + offset);
    }

    /// Checks the range and the state of all pages while the caller holds the lock.
    bool HasState(SIZE_T offset, SIZE_T length, DWORD state) const {
        if (!base_ || offset < page_ || offset >= kSize || length == 0 || length > kSize - offset ||
            offset % page_ || length % page_) return false;
        const SIZE_T end = offset + length;
        while (offset < end) {
            MEMORY_BASIC_INFORMATION info{};
            if (!VirtualQuery(Address(offset), &info, sizeof(info)) ||
                info.AllocationBase != base_ || info.State != state) return false;
            offset += info.RegionSize;
        }
        return true;
    }

    std::byte* base_{};
    SIZE_T page_{};
    std::mutex mutex_;
};
