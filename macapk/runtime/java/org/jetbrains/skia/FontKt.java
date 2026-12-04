package org.jetbrains.skia;

import org.jetbrains.skia.impl.Managed;

/** JNI entry points for a sized Skia typeface. */
public final class FontKt {
    private FontKt() {}

    /** Allocates a font using the given typeface and pixel size. */
    public static native long _nMakeTypefaceSize(long typeface, float size);

    /** Returns the finalizer supplied by Skiko. */
    private static native long Font_nGetFinalizer();

    /** Frees a font allocated by Skiko. */
    public static void delete(long font) {
        if (font != 0) Managed._nInvokeFinalizer(Font_nGetFinalizer(), font);
    }
}
