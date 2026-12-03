#include "heap_window.h"

#include <atomic>
#include <cstdio>
#include <thread>

/// Reports a failed host assertion, including the source line.
#define VERIFY(condition) do { \
    if (!(condition)) { std::fprintf(stderr, "line %d: %s\n", __LINE__, #condition); return 1; } \
} while (false)

/// Checks high-heap mapping, protection, contention and reuse on the Windows host.
int main() {
    {
        HeapWindow heap;
        VERIFY(reinterpret_cast<std::uintptr_t>(heap.Base()) == HeapWindow::kPreferredBase);
        HeapWindow overlap;
        VERIFY(!overlap.Base());
        const SIZE_T page = heap.PageSize();
        const SIZE_T last = HeapWindow::kSize - page;
        VERIFY(!heap.Commit(0, page));
        VERIFY(!heap.Commit(page + 1, page));
        VERIFY(!heap.Commit(page, 0));
        VERIFY(!heap.Commit(last, 2 * page));
        auto* top = heap.Commit(last, page);
        VERIFY(top != nullptr);
        top[page - 1] = std::byte{0xA5};
        VERIFY(heap.Protect(last, page, PAGE_READONLY));
        MEMORY_BASIC_INFORMATION info{};
        VERIFY(VirtualQuery(top, &info, sizeof(info)) && info.Protect == PAGE_READONLY);
        VERIFY(top[page - 1] == std::byte{0xA5});
        VERIFY(!heap.Protect(last, page, PAGE_EXECUTE_READWRITE));
        VERIFY(heap.Protect(last, page, PAGE_NOACCESS));
        VERIFY(VirtualQuery(top, &info, sizeof(info)) && info.Protect == PAGE_NOACCESS);
        VERIFY(heap.Decommit(last, page));
        VERIFY(!heap.Decommit(last, page));
        VERIFY(VirtualQuery(top, &info, sizeof(info)) && info.State == MEM_RESERVE);
        VERIFY(heap.Commit(last, page) == top && top[page - 1] == std::byte{0});

        std::atomic<unsigned> wins{0};
        auto claim = [&] { if (heap.Commit(page, page)) ++wins; };
        std::thread one(claim);
        std::thread two(claim);
        one.join();
        two.join();
        VERIFY(wins == 1);
        VERIFY(!heap.Commit(page, 2 * page));
        VERIFY(heap.Commit(2 * page, page));
        std::printf("page=%zu competing claims=%u\n", page, wins.load());
    }
    HeapWindow reopened;
    VERIFY(reopened.Base());
    std::puts("ART heap window tests PASS");
}
