import java.lang.reflect.Field;
import java.lang.reflect.Method;
import org.jetbrains.skia.CanvasKt;
import org.jetbrains.skia.FontKt;
import org.jetbrains.skia.FontMgrKt;
import org.jetbrains.skia.PaintKt;
import org.jetbrains.skia.PixmapKt;
import org.jetbrains.skia.SurfaceKt;
import org.jetbrains.skia.impl.RefCnt;

/** Verifies real Skia raster output under ART using the product's ARM64 Skiko DLL. */
public final class SkiaRasterProbe {
    /** Renders a known color and verifies that Skia wrote it into a native pixel buffer. */
    public static void main(String[] args) throws Exception {
        Method load = Runtime.class.getDeclaredMethod("nativeLoad", String.class, ClassLoader.class, Class.class);
        load.setAccessible(true);
        Object failure = load.invoke(null, args[0], SkiaRasterProbe.class.getClassLoader(), SkiaRasterProbe.class);
        if (failure != null) throw new UnsatisfiedLinkError(failure.toString());
        Class<?> unsafeClass = Class.forName("sun.misc.Unsafe");
        Field field = unsafeClass.getDeclaredField("theUnsafe");
        field.setAccessible(true);
        Object unsafe = field.get(null);
        Method allocate = unsafeClass.getMethod("allocateMemory", long.class);
        Method release = unsafeClass.getMethod("freeMemory", long.class);
        Method getInt = unsafeClass.getMethod("getInt", long.class);
        final int side = 64;
        final int rowBytes = side * 4;
        final int byteCount = rowBytes * side;
        long buffer = (Long) allocate.invoke(unsafe, (long) byteCount);
        long surface = 0;
        long pixmap = 0;
        long manager = 0;
        long typeface = 0;
        long font = 0;
        long paint = 0;
        try {
            surface = SurfaceKt._nMakeRasterN32Premul(side, side);
            if (surface == 0) throw new AssertionError("Skia raster surface creation failed");
            long canvas = SurfaceKt._nGetCanvas(surface);
            CanvasKt._nClear(canvas, 0xff2468ac);
            pixmap = PixmapKt.Pixmap_nMake(side, side, 6, 3, 0, buffer, rowBytes);
            if (pixmap == 0 || !SurfaceKt._nReadPixelsToPixmap(surface, pixmap, 0, 0)) {
                throw new AssertionError("Skia pixel readback failed");
            }
            for (int offset = 0; offset < byteCount; offset += 4) {
                if ((Integer) getInt.invoke(unsafe, buffer + offset) != 0xff2468ac) {
                    throw new AssertionError("Unexpected pixel at offset " + offset);
                }
            }
            System.out.println("skia.raster.argb=ff2468ac");

            manager = FontMgrKt._nDefault();
            if (manager == 0) throw new AssertionError("Host font manager unavailable");
            typeface = FontMgrKt._nMatchFamilyStyle(manager, "Segoe UI", 400 | (5 << 16));
            if (typeface == 0) throw new AssertionError("Segoe UI typeface unavailable");
            font = FontKt._nMakeTypefaceSize(typeface, 20);
            paint = PaintKt.Paint_nMake();
            if (font == 0 || paint == 0) throw new AssertionError("Skia font or paint allocation failed");
            PaintKt._nSetColor(paint, 0xffffffff);
            CanvasKt._nDrawString(canvas, "ART", 4, 28, font, paint);
            if (!SurfaceKt._nReadPixelsToPixmap(surface, pixmap, 0, 0)) throw new AssertionError("Text readback failed");
            int white = 0;
            for (int y = 0; y < side; y++) {
                for (int x = 0; x < side; x++) {
                    int pixel = (Integer) getInt.invoke(unsafe, buffer + y * rowBytes + x * 4);
                    if (pixel == 0xffffffff) white++;
                    if ((y >= 29 || x < 3) && pixel != 0xff2468ac) throw new AssertionError("Glyph escaped its bounds");
                }
            }
            if (white < 30) throw new AssertionError("No visible Skia glyphs: " + white);
            System.out.println("skia.text=PASS");
        } finally {
            PaintKt.delete(paint);
            FontKt.delete(font);
            RefCnt.unref(typeface);
            RefCnt.unref(manager);
            if (pixmap != 0) PixmapKt.delete(pixmap);
            RefCnt.unref(surface);
            release.invoke(unsafe, buffer);
        }
    }
}
