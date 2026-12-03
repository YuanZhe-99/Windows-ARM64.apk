import java.lang.reflect.Field;
import java.lang.reflect.Method;
import org.jetbrains.skia.CanvasKt;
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
        long buffer = (Long) allocate.invoke(unsafe, 64L);
        long surface = 0;
        long pixmap = 0;
        try {
            surface = SurfaceKt._nMakeRasterN32Premul(4, 4);
            if (surface == 0) throw new AssertionError("Skia raster surface creation failed");
            CanvasKt._nClear(SurfaceKt._nGetCanvas(surface), 0xff2468ac);
            pixmap = PixmapKt.Pixmap_nMake(4, 4, 6, 3, 0, buffer, 16);
            if (pixmap == 0 || !SurfaceKt._nReadPixelsToPixmap(surface, pixmap, 0, 0)) {
                throw new AssertionError("Skia pixel readback failed");
            }
            for (int offset = 0; offset < 64; offset += 4) {
                if ((Integer) getInt.invoke(unsafe, buffer + offset) != 0xff2468ac) {
                    throw new AssertionError("Unexpected pixel at offset " + offset);
                }
            }
            System.out.println("skia.raster.argb=ff2468ac");
        } finally {
            if (pixmap != 0) PixmapKt.delete(pixmap);
            RefCnt.unref(surface);
            release.invoke(unsafe, buffer);
        }
    }
}
