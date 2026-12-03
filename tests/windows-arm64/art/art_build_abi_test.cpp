#include "art_build_abi.h"

// Linking both objects from this file must reject the overlapping ART layouts.
#ifdef NDEBUG
extern "C" int ArtReleaseLayout() { return 1; }
#else
extern "C" int ArtDebugLayout() { return 1; }
#endif
