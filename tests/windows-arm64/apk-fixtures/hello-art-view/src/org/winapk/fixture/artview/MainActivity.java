package org.winapk.fixture.artview;

import android.app.Activity;
import android.content.Context;
import android.graphics.Canvas;
import android.graphics.Paint;
import android.os.Bundle;
import android.util.Log;
import android.view.KeyEvent;
import android.view.MotionEvent;
import android.view.View;

/** Displays an app-owned drawing whose color changes in response to input. */
public final class MainActivity extends Activity {
    private Drawing drawing;

    /** Installs the drawing as the Activity's content view. */
    @Override protected void onCreate(Bundle state) {
        super.onCreate(state);
        drawing = new Drawing(this);
        setContentView(drawing);
    }

    /** Observes the Activity's pointer dispatch and schedules a visible redraw. */
    @Override public boolean dispatchTouchEvent(MotionEvent event) {
        if (drawing == null) return super.dispatchTouchEvent(event);
        if (event.getActionMasked() == MotionEvent.ACTION_UP) {
            drawing.color = 0xff119933;
            drawing.invalidate();
            Log.i("ARTView", "pointer=up; redrawing");
        }
        return true;
    }

    /** Makes delivered committed text and Back observable as distinct frame colors. */
    @Override public boolean dispatchKeyEvent(KeyEvent event) {
        if (drawing == null || event.getAction() != KeyEvent.ACTION_DOWN) return super.dispatchKeyEvent(event);
        if (event.getKeyCode() == KeyEvent.KEYCODE_BACK) {
            drawing.color = 0xff9132b0;
        } else if (event.getUnicodeChar() == '界') {
            drawing.color = 0xffcc7711;
        } else {
            return super.dispatchKeyEvent(event);
        }
        drawing.invalidate();
        return true;
    }

    /** Draws deterministic colors through Android's public View and Canvas APIs. */
    private static final class Drawing extends View {
        private final Paint paint = new Paint();
        private int color = 0xffac6824;

        /** Creates the content view in the Activity's context. */
        Drawing(Context context) { super(context); }

        /** Paints the background and a centered square whose color indicates input delivery. */
        @Override protected void onDraw(Canvas canvas) {
            canvas.drawColor(0xff2468ac);
            paint.setColor(color);
            canvas.drawRect(getWidth() / 4f, getHeight() / 4f, 3 * getWidth() / 4f, 3 * getHeight() / 4f, paint);
        }

    }
}
