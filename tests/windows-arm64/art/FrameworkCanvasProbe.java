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
        for (int y = 0; y < 8; y++) {
            for (int x = 0; x < 12; x++) {
                int expected = x >= 2 && x < 6 && y >= 2 && y < 5 ? 0xffac6824 : 0xff2468ac;
                if (bitmap.getPixel(x, y) != expected) throw new AssertionError("Wrong pixel at " + x + "," + y);
            }
        }
        canvas.setBitmap(null);
        bitmap.recycle();
        System.out.println("framework.canvas.rect=PASS");
    }
}
