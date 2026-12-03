#include "base/logging.h"

#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <fstream>
#include <sstream>
#include <atomic>
#include <mutex>

namespace android::base {
namespace {
std::atomic<LogSeverity> minimum{INFO};
std::mutex logger_lock;
LogFunction logger = StderrLogger;
AbortFunction aborter = DefaultAborter;
}

/// Writes a formatted diagnostic to stderr.
void StderrLogger(LogId, LogSeverity, const char*, const char* file, unsigned line, const char* text) {
    std::fprintf(stderr, "%s:%u: %s\n", file, line, text);
}

/// Terminates a process on a fatal runtime diagnostic.
void DefaultAborter(const char*) { std::abort(); }

/// Changes the diagnostic sink and returns the preceding callback.
LogFunction SetLogger(LogFunction&& replacement) {
    std::lock_guard hold(logger_lock);
    logger.swap(replacement);
    return std::move(replacement);
}

/// Installs ART's own fatal handler and selected diagnostic sink.
void InitLogging(char*[], LogFunction&& replacement, AbortFunction&& on_abort) {
    std::lock_guard hold(logger_lock);
    logger = std::move(replacement);
    aborter = std::move(on_abort);
}

/// Temporarily changes the process diagnostic threshold.
ScopedLogSeverity::ScopedLogSeverity(LogSeverity severity) : old_(minimum.exchange(severity)) {}

/// Restores the preceding diagnostic threshold.
ScopedLogSeverity::~ScopedLogSeverity() { minimum.store(old_); }

/// Holds one message for the standalone MemMap test's stderr logger.
class LogMessageData {
public:
    const char* file;
    unsigned line;
    LogSeverity severity;
    int error;
    std::ostringstream message;
};

/// Starts collecting an ART diagnostic.
LogMessage::LogMessage(const char* file, unsigned line, LogSeverity severity, const char*, int error)
    : data_(new LogMessageData{file, line, severity, error, {}}) {}

/// Writes diagnostics and terminates on ART's fatal assertions.
LogMessage::~LogMessage() {
    if (data_->error >= 0) data_->message << ": " << std::strerror(data_->error);
    const std::string text = data_->message.str();
    LogFunction log;
    AbortFunction fatal;
    {
        std::lock_guard hold(logger_lock);
        log = logger;
        if (data_->severity == FATAL) fatal = aborter;
    }
    log(DEFAULT, data_->severity, nullptr, data_->file, data_->line, text.c_str());
    if (fatal) { fatal(text.c_str()); std::abort(); }
}

/// Returns the stream backing the LOG macro.
std::ostream& LogMessage::stream() { return data_->message; }

/// Enables informational and higher severity test diagnostics.
bool ShouldLog(LogSeverity severity, const char*) { return severity >= minimum.load(); }
}  // namespace android::base

#ifndef ART_RUNTIME_LOGGING
namespace art {
LogVerbosity gLogVerbosity{};

/// Copies diagnostics from an available file to the test logger.
bool PrintFileToLog(const std::string& path, android::base::LogSeverity level) {
    std::ifstream file(path);
    std::string line;
    while (std::getline(file, line)) LOG(level) << line;
    return file.eof();
}
}  // namespace art
#endif
