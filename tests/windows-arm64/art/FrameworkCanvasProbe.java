import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.Paint;

/** Verifies that framework Canvas changes the pixels of its Android Bitmap under ART. */
public final class FrameworkCanvasProbe {
    /** Draws a known rectangle, checks foreground and background, and releases the backing. */
    public static void main(String[] args) {
        System.setProperty("winapk.art.raster", "true");
        Bitmap bitmap = Bitmap.createBitmapWithCanvasBacking(12, 8);
        Canvas canvas = new Canvas(bitmap);
        Paint paint = new Paint();
        paint.setColor(0xffac6824);
        canvas.drawColor(0xff2468ac);
        canvas.drawRect(2, 2, 6, 5, paint);
        int base = canvas.save();
        if (base != 1 || canvas.getSaveCount() != 2) throw new AssertionError("Bad initial save count");
        canvas.translate(7, 2);
        if (!canvas.clipRect(1, 1, 3, 4)) throw new AssertionError("Clip unexpectedly empty");
        canvas.drawColor(0xff119933);
        if (canvas.clipRect(4, 5, 7, 9)) throw new AssertionError("Disjoint clip stayed nonempty");
        canvas.drawColor(0xffff00ff);
        canvas.restoreToCount(base);
        if (canvas.getSaveCount() != 1) throw new AssertionError("Saved clip was not restored");
        canvas.drawRect(0, 0, 1, 1, paint);
        for (int y = 0; y < 8; y++) {
            for (int x = 0; x < 12; x++) {
                int expected = x >= 2 && x < 6 && y >= 2 && y < 5 ? 0xffac6824 : 0xff2468ac;
                if (x >= 8 && x < 10 && y >= 3 && y < 6) expected = 0xff119933;
                if (x == 0 && y == 0) expected = 0xffac6824;
                if (bitmap.getPixel(x, y) != expected) throw new AssertionError("Wrong pixel at " + x + "," + y);
            }
        }
        bitmap.setPixels(new int[] { 0x00010203 }, 0, 1, 0, 0, 1, 1);
        canvas.drawColor(0);
        if (bitmap.getPixel(0, 0) != 0x00010203 || bitmap.getPixel(2, 2) != 0) {
            throw new AssertionError("Full transparent clear changed its straight-ARGB semantics");
        }
        canvas.drawRect(2, 2, 3, 3, paint);
        if (bitmap.getPixel(2, 2) != 0xffac6824 || bitmap.getPixel(3, 3) != 0) {
            throw new AssertionError("Skia draw failed after the full transparent clear");
        }
        canvas.setBitmap(null);
        bitmap.setPixel(11, 7, 0xff011223);
        bitmap.reconfigure(6, 4, Bitmap.Config.ARGB_8888);
        canvas.setBitmap(bitmap);
        canvas.drawColor(0xff2468ac);
        canvas.setBitmap(null);
        bitmap.reconfigure(12, 8, Bitmap.Config.ARGB_8888);
        if (bitmap.getPixel(0, 0) != 0xff2468ac || bitmap.getPixel(11, 7) != 0xff011223) {
            throw new AssertionError("Clear wrote outside the reconfigured bitmap dimensions");
        }
        bitmap.recycle();
        System.out.println("framework.canvas.rect=PASS");
        System.out.println("framework.canvas.clip-transform=PASS");

        Bitmap text = Bitmap.createBitmapWithCanvasBacking(64, 48);
        canvas.setBitmap(text);
        canvas.drawColor(0xff2468ac);
        paint.setColor(0xffffffff);
        paint.setTextSize(20);
        canvas.drawText("ART", 4, 28, paint);
        int visible = 0;
        for (int y = 0; y < 48; y++) {
            for (int x = 0; x < 64; x++) {
                int pixel = text.getPixel(x, y);
                if (pixel == 0xffffffff) visible++;
                if (y >= 29 && pixel != 0xff2468ac) throw new AssertionError("Glyph escaped its bounds");
            }
        }
        if (visible < 30) throw new AssertionError("Canvas text did not draw visible glyphs");
        canvas.setBitmap(null);
        text.recycle();
        System.out.println("framework.canvas.text=PASS");
    }
}
