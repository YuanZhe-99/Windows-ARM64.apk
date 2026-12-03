package org.winapk.fixture.artlifecycle;

import android.app.Activity;
import android.os.Bundle;
import android.util.Log;

/** Verifies APK resources and the real Framework lifecycle independently of Canvas. */
public final class MainActivity extends Activity {
    private boolean created;

    /** Verifies that the installed APK supplies its compiled string resource. */
    @Override protected void onCreate(Bundle state) {
        super.onCreate(state);
        String title = getString(R.string.app_name);
        if (!"ART lifecycle".equals(title)) throw new AssertionError("Wrong APK resource: " + title);
        created = true;
        Log.i("ARTLifecycle", "resource=" + title + " lifecycle=onCreate-return");
    }

    /** Checks that the same instance receives onResume after onCreate returns. */
    @Override protected void onResume() {
        super.onResume();
        if (!created) throw new AssertionError("onResume preceded successful onCreate");
        Log.i("ARTLifecycle", "lifecycle=onResume");
    }
}
