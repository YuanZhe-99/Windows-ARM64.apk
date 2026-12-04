package org.winapk.fixture.artview;

import android.app.Activity;
import android.content.Context;
import android.graphics.Canvas;
import android.graphics.Paint;
import android.os.Bundle;
import android.util.Log;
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
            drawing.tapped = true;
            drawing.invalidate();
            Log.i("ARTView", "pointer=up; redrawing");
        }
        return true;
    }

    /** Draws deterministic colors through Android's public View and Canvas APIs. */
    private static final class Drawing extends View {
        private final Paint paint = new Paint();
        private boolean tapped;

        /** Creates the content view in the Activity's context. */
        Drawing(Context context) { super(context); }

        /** Paints the background and a centered square whose color indicates input delivery. */
        @Override protected void onDraw(Canvas canvas) {
            canvas.drawColor(0xff2468ac);
            paint.setColor(tapped ? 0xff119933 : 0xffac6824);
            canvas.drawRect(getWidth() / 4f, getHeight() / 4f, 3 * getWidth() / 4f, 3 * getHeight() / 4f, paint);
        }

    }
}
