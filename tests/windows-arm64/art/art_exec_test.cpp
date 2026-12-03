#include "exec_utils.h"

#include <cstdio>
#include <string>
#include <vector>

/// Checks that the interpreter rejects the synchronous and timed compiler paths.
int main() {
    std::vector<std::string> args{"dex2oat.exe", "--help"};
    bool timed_out = true;
    std::string error;
    if (art::Exec(args, &error) || error.find("AOT compiler") == std::string::npos) return 1;
    error.clear();
    if (art::ExecAndReturnCode(args, 10, &timed_out, &error) != -1 || timed_out || error.empty()) return 1;
    std::puts("ART interpreter refuses AOT subprocesses");
    return 0;
}
