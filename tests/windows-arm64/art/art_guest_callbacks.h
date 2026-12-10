#pragma once

#include <cstddef>
#include <jni.h>

using ArtGuestLoad = int (*)(JNIEnv*, jobject, const char*, char*, size_t);
using ArtGuestBind = void (*)(JNIEnv*, jobject, jclass);

/// The host configures these before starting ART. Standalone probes can leave both null.
extern ArtGuestLoad art_windows_guest_load;
extern ArtGuestBind art_windows_guest_bind;
