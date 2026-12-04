package org.jetbrains.skia;

/** JNI entry points for choosing a font from the Skiko host font manager. */
public final class FontMgrKt {
    private FontMgrKt() {}

    /** Returns a reference to the host's default font manager. */
    public static native long _nDefault();

    /** Resolves the requested family and packed weight, width and slant. */
    public static native long _nMatchFamilyStyle(long manager, String family, int style);
}
