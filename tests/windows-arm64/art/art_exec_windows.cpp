#include "exec_utils.h"

namespace art {
/// Refuses compiler subprocesses in the Windows interpreter-only runtime.
int ExecAndReturnCode(std::vector<std::string>&, std::string* error) {
    *error = "Windows ART interpreter cannot launch an AOT compiler";
    return -1;
}

/// Returns failure to the requesting runtime subsystem.
bool Exec(std::vector<std::string>& arguments, std::string* error) {
    return ExecAndReturnCode(arguments, error) == 0;
}

/// Refuses timed compiler subprocesses before process creation.
int ExecAndReturnCode(std::vector<std::string>& arguments, time_t, bool* timed_out, std::string* error) {
    if (timed_out) *timed_out = false;
    return ExecAndReturnCode(arguments, error);
}
}
