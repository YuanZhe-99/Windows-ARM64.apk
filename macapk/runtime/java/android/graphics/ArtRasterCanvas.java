package android.graphics;

import java.lang.reflect.Field;
import java.lang.reflect.Method;
import java.util.ArrayDeque;
import org.jetbrains.skia.CanvasKt;
import org.jetbrains.skia.FontKt;
import org.jetbrains.skia.FontMgrKt;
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
    private final int width;
    private final int height;
    private final int pixelCount;
    private final ArrayDeque<State> states = new ArrayDeque<>();
    private State state;

    /** Tracks the device clip and translation so clipRect can report empty intersections. */
    private record State(float dx, float dy, float left, float top, float right, float bottom) {}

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
        long fontManager;
        long typeface;

        /** Reserves a pixel buffer for the raster surface. */
        Allocation(int count) { pixels = MEMORY.allocateMemory(count * 4L); }

        /** Releases the native resources exactly once through the Cleaner. */
        @Override public void run() {
            PaintKt.delete(paint);
            RefCnt.unref(surface);
            RefCnt.unref(typeface);
            RefCnt.unref(fontManager);
            MEMORY.freeMemory(pixels);
        }
    }

    /** Creates a Skia surface over process-local memory sized for the target bitmap. */
    ArtRasterCanvas(int width, int height) {
        final long count = (long) width * height;
        if (width <= 0 || height <= 0 || count > MAX_PIXELS) {
            throw new IllegalArgumentException("Unsupported ART bitmap dimensions: " + width + "x" + height);
        }
        this.width = width;
        this.height = height;
        pixelCount = (int) count;
        state = new State(0, 0, 0, 0, width, height);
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

    /** Returns the save count before pushing the current transform and clip. */
    int save() {
        int previous = saveCount();
        states.push(state);
        CanvasKt._nSave(canvas);
        return previous;
    }

    /** Restores the last saved transform and clip. */
    void restore() {
        if (!states.isEmpty()) {
            state = states.pop();
            CanvasKt._nRestore(canvas);
        }
    }

    /** Returns one for the initial canvas state. */
    int saveCount() { return states.size() + 1; }

    /** Moves the user-space origin while keeping the current device-space clip. */
    void translate(float dx, float dy) {
        CanvasKt._nTranslate(canvas, dx, dy);
        state = new State(state.dx + dx, state.dy + dy, state.left, state.top, state.right, state.bottom);
    }

    /** Intersects the clip with a translated rectangle and reports whether it remains nonempty. */
    boolean clipRect(float left, float top, float right, float bottom) {
        boolean valid = left < right && top < bottom;
        CanvasKt._nClipRect(canvas, valid ? left : 0, valid ? top : 0,
                valid ? right : 0, valid ? bottom : 0, 1, false);
        if (!valid) {
            state = new State(state.dx, state.dy, 0, 0, 0, 0);
            return false;
        }
        state = new State(state.dx, state.dy, Math.max(state.left, left + state.dx),
                Math.max(state.top, top + state.dy), Math.min(state.right, right + state.dx),
                Math.min(state.bottom, bottom + state.dy));
        return state.left < state.right && state.top < state.bottom;
    }

    /** Fills the device clip with a straight-ARGB color using source replacement. */
    void drawColor(int[] target, int color) {
        if (state.left == 0 && state.top == 0 && state.right == width && state.bottom == height) {
            // A following Skia draw uploads the bitmap before blending. A full
            // replacement here needs neither its old pixels nor Skia's output.
            if ((color >>> 24) == 255) {
                java.util.Arrays.fill(target, 0, pixelCount, color);
                return;
            }
            if (color == 0) {
                for (int i = 0; i < pixelCount; i++) {
                    // Preserve the invisible channels of already transparent pixels,
                    // as readBack does when the premultiplied value stays zero.
                    if ((target[i] >>> 24) != 0) target[i] = 0;
                }
                return;
            }
        }
        upload(target);
        CanvasKt._nClear(canvas, color);
        readBack(target);
    }

    /** Draws a filled rectangle through the current Skia translation and clip. */
    void drawRect(int[] target, float left, float top, float right, float bottom, Paint paint) {
        preparePaint(paint);
        upload(target);
        CanvasKt._nDrawRect(canvas, left, top, right, bottom, allocation.paint);
        readBack(target);
    }

    /** Draws unshaped text with the default Windows typeface. */
    void drawText(int[] target, String text, float x, float baseline, Paint paint) {
        preparePaint(paint);
        if (paint.getTypeface() != null || paint.getTextAlign() != Paint.Align.LEFT ||
                paint.getTextScaleX() != 1 || paint.getTextSkewX() != 0 || paint.isUnderlineText() || paint.isStrikeThruText()) {
            throw new UnsupportedOperationException("ART Canvas supports default-font left-aligned text");
        }
        if (allocation.fontManager == 0) allocation.fontManager = FontMgrKt._nDefault();
        if (allocation.fontManager == 0) throw new IllegalStateException("No Windows font manager");
        if (allocation.typeface == 0) {
            allocation.typeface = FontMgrKt._nMatchFamilyStyle(allocation.fontManager, "Segoe UI", 400 | (5 << 16));
        }
        if (allocation.typeface == 0) throw new IllegalStateException("Segoe UI unavailable");
        long font = FontKt._nMakeTypefaceSize(allocation.typeface, paint.getTextSize());
        if (font == 0) throw new IllegalStateException("Skia font allocation failed");
        try {
            upload(target);
            CanvasKt._nDrawString(canvas, text, x, baseline, font, allocation.paint);
            readBack(target);
        } finally {
            FontKt.delete(font);
        }
    }

    /** Binds the supported solid fill attributes to the Skia paint. */
    private void preparePaint(Paint paint) {
        if (paint.getStyle() != Paint.Style.FILL || paint.getShader() != null || paint.getColorFilter() != null ||
                paint.getXfermode() != null) throw new UnsupportedOperationException("ART Canvas requires a solid fill");
        PaintKt._nSetColor(allocation.paint, paint.getColor());
        PaintKt._nSetAntiAlias(allocation.paint, paint.isAntiAlias());
    }

    /** Converts the bitmap's straight pixels to the premultiplied raster representation. */
    private static int premultiply(int pixel) {
        final int a = pixel >>> 24;
        if (a == 255) return pixel;
        return (a << 24) | ((((pixel >>> 16 & 255) * a + 127) / 255) << 16)
                | ((((pixel >>> 8 & 255) * a + 127) / 255) << 8) | ((pixel & 255) * a + 127) / 255;
    }

    /** Seeds Skia from the current bitmap pixels, including edits made outside this Canvas. */
    private void upload(int[] target) {
        for (int i = 0; i < pixelCount; i++) MEMORY.putInt(allocation.pixels + i * 4L, premultiply(target[i]));
    }

    /** Copies changed raster pixels into the straight-ARGB bitmap without rounding untouched pixels. */
    private void readBack(int[] target) {
        for (int i = 0; i < pixelCount; i++) {
            final int pixel = MEMORY.getInt(allocation.pixels + i * 4L);
            if (pixel == premultiply(target[i])) continue;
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
