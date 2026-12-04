package android.graphics;

import java.lang.reflect.Field;
import java.lang.reflect.Method;
import org.jetbrains.skia.CanvasKt;
import org.jetbrains.skia.PaintKt;
import org.jetbrains.skia.SurfaceKt;
import org.jetbrains.skia.impl.RefCnt;
import sun.misc.Unsafe;

/** Owns a Windows ART Skia surface whose premultiplied pixels can be presented as straight ARGB. */
final class ArtRasterCanvas implements AutoCloseable {
    private static final int BGRA_8888 = 6;
    private static final int PREMUL = 2;
    private static final int MAX_PIXELS = 16 * 1024 * 1024;
    private static final Unsafe MEMORY = memory();
    private static final Method REGISTER_CLEANUP;
    private static final Method RUN_CLEANUP;

    static {
        try {
            Class<?> type = Class.forName("sun.misc.Cleaner");
            REGISTER_CLEANUP = type.getMethod("create", Object.class, Runnable.class);
            RUN_CLEANUP = type.getMethod("clean");
        } catch (ReflectiveOperationException failure) {
            throw new ExceptionInInitializerError(failure);
        }
    }

    private final Allocation allocation;
    private final Object cleanable;
    private final long canvas;
    private final int pixelCount;

    /** Uses the ART loader's bundled Skiko mapping and obtains access to the pixel storage. */
    private static Unsafe memory() {
        System.loadLibrary("winapk_skiko");
        try {
            Field field = Unsafe.class.getDeclaredField("theUnsafe");
            field.setAccessible(true);
            return (Unsafe) field.get(null);
        } catch (ReflectiveOperationException failure) {
            throw new ExceptionInInitializerError(failure);
        }
    }

    /** Frees the Skia resources before releasing the memory referenced by the surface. */
    private static final class Allocation implements Runnable {
        final long pixels;
        long surface;
        long paint;

        /** Reserves a pixel buffer for the raster surface. */
        Allocation(int count) { pixels = MEMORY.allocateMemory(count * 4L); }

        /** Releases the native resources exactly once through the Cleaner. */
        @Override public void run() {
            PaintKt.delete(paint);
            RefCnt.unref(surface);
            MEMORY.freeMemory(pixels);
        }
    }

    /** Creates a Skia surface over process-local memory sized for the target bitmap. */
    ArtRasterCanvas(int width, int height) {
        final long count = (long) width * height;
        if (width <= 0 || height <= 0 || count > MAX_PIXELS) {
            throw new IllegalArgumentException("Unsupported ART bitmap dimensions: " + width + "x" + height);
        }
        pixelCount = (int) count;
        allocation = new Allocation(pixelCount);
        try {
            cleanable = REGISTER_CLEANUP.invoke(null, this, allocation);
        } catch (ReflectiveOperationException failure) {
            allocation.run();
            throw new IllegalStateException("Could not register ART raster cleanup", failure);
        }
        try {
            allocation.surface = SurfaceKt._nMakeRasterDirect(width, height, BGRA_8888, PREMUL,
                    0, allocation.pixels, width * 4, null);
            if (allocation.surface == 0) throw new IllegalStateException("Could not create ART Skia raster");
            canvas = SurfaceKt._nGetCanvas(allocation.surface);
            allocation.paint = PaintKt.Paint_nMake();
            if (canvas == 0 || allocation.paint == 0) throw new IllegalStateException("Could not create ART Skia paint");
        } catch (RuntimeException | Error failure) {
            close();
            throw failure;
        }
    }

    /** Copies the bitmap into Skia, draws an axis-aligned filled rectangle, then copies back. */
    void drawRect(int[] target, float left, float top, float right, float bottom, Paint paint) {
        if (paint.getStyle() != Paint.Style.FILL || paint.getShader() != null || paint.getColorFilter() != null ||
                paint.getXfermode() != null) throw new UnsupportedOperationException("ART Canvas requires a solid fill");
        for (int i = 0; i < pixelCount; i++) {
            final int pixel = target[i];
            final int a = pixel >>> 24;
            int premul = pixel;
            if (a != 255) {
                premul = (a << 24) | ((((pixel >>> 16 & 255) * a + 127) / 255) << 16)
                        | ((((pixel >>> 8 & 255) * a + 127) / 255) << 8) | ((pixel & 255) * a + 127) / 255;
            }
            MEMORY.putInt(allocation.pixels + i * 4L, premul);
        }
        PaintKt._nSetColor(allocation.paint, paint.getColor());
        PaintKt._nSetAntiAlias(allocation.paint, paint.isAntiAlias());
        CanvasKt._nDrawRect(canvas, left, top, right, bottom, allocation.paint);
        for (int i = 0; i < pixelCount; i++) {
            final int pixel = MEMORY.getInt(allocation.pixels + i * 4L);
            final int a = pixel >>> 24;
            if (a == 255) target[i] = pixel;
            else if (a != 0) {
                target[i] = (a << 24) | ((((pixel >>> 16 & 255) * 255 + a / 2) / a) << 16)
                        | ((((pixel >>> 8 & 255) * 255 + a / 2) / a) << 8) | ((pixel & 255) * 255 + a / 2) / a;
            } else target[i] = 0;
        }
        java.lang.ref.Reference.reachabilityFence(this);
    }

    /** Releases the surface when its Canvas stops using it. */
    @Override public void close() {
        try {
            RUN_CLEANUP.invoke(cleanable);
        } catch (ReflectiveOperationException failure) {
            throw new IllegalStateException("Could not release ART raster", failure);
        }
    }
}
