#pragma once

// ART changes C++ object layout with NDEBUG. The linker must reject mixed objects.
#ifdef NDEBUG
#pragma detect_mismatch("ART_runtime_layout", "Release")
#else
#pragma detect_mismatch("ART_runtime_layout", "Debug")
#endif
