#include <android/log.h>

#include <cstdarg>
#include <cstdio>
#include <cstdlib>
#include <mutex>

namespace {
std::mutex log_lock;
}

/// Writes one Android native diagnostic to the Windows runtime's stderr stream.
extern "C" int __android_log_write(int priority, const char* tag, const char* text) {
    std::lock_guard lock(log_lock);
    return std::fprintf(stderr, "%d %s: %s\n", priority, tag ? tag : "ART", text ? text : "") < 0 ? -1 : 1;
}

/// Formats and writes one Android native diagnostic.
extern "C" int __android_log_print(int priority, const char* tag, const char* format, ...) {
    char text[4096]{};
    va_list args;
    va_start(args, format);
    std::vsnprintf(text, sizeof(text), format, args);
    va_end(args);
    return __android_log_write(priority, tag, text);
}

/// Reports and terminates an Android native assertion on the Windows host.
extern "C" void __android_log_assert(const char* condition, const char* tag, const char* format, ...) {
    char text[4096]{};
    if (format) {
        va_list args;
        va_start(args, format);
        std::vsnprintf(text, sizeof(text), format, args);
        va_end(args);
    } else {
        std::snprintf(text, sizeof(text), "assertion failed: %s", condition ? condition : "unknown condition");
    }
    __android_log_write(ANDROID_LOG_FATAL, tag, text);
    std::abort();
}

/// Records one platform error event in the Windows process diagnostic stream.
extern "C" int __android_log_error_write(int tag, const char* subtag, int32_t uid, const char* data, uint32_t length) {
    std::lock_guard lock(log_lock);
    const int printed = std::fprintf(stderr, "Android event %d %s uid=%d (%u bytes)\n", tag,
                                     subtag ? subtag : "", uid, length);
    if (printed < 0) return -1;
    if (data && length && std::fwrite(data, 1, length, stderr) != length) return -1;
    return 1;
}
