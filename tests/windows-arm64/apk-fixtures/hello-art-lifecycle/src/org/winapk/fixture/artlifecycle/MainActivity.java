package org.winapk.fixture.artlifecycle;

import android.app.Activity;
import android.os.Bundle;
import android.system.ErrnoException;
import android.system.Os;
import android.system.OsConstants;
import android.util.Log;
import java.io.File;
import java.io.FileInputStream;
import java.io.IOException;
import java.io.RandomAccessFile;
import java.util.concurrent.CountDownLatch;

/** Verifies APK resources and the real Framework lifecycle independently of Canvas. */
public final class MainActivity extends Activity {
    private boolean created;
    private final CountDownLatch shutdown = new CountDownLatch(1);
    private boolean releaseOnDestroy;

    /** Verifies that the installed APK supplies its compiled string resource. */
    @Override protected void onCreate(Bundle state) {
        super.onCreate(state);
        String title = getString(R.string.app_name);
        if (!"ART lifecycle".equals(title)) throw new AssertionError("Wrong APK resource: " + title);
        String mode = System.getenv("WINAPK_TEST_LIFECYCLE");
        if ("crash".equals(mode)) throw new UnsatisfiedLinkError("T03 missing native binding");
        releaseOnDestroy = "release-jvm".equals(mode);
        if (releaseOnDestroy || "hold-jvm".equals(mode)) {
            Thread blocker = new Thread(new Runnable() {
                @Override public void run() {
                    try { shutdown.await(); }
                    catch (InterruptedException e) { Thread.currentThread().interrupt(); }
                }
            }, "T03-shutdown-blocker");
            blocker.setDaemon(false);
            blocker.start();
        }
        if ("libcore".equals(mode)) checkLibcore();
        created = true;
        Log.i("ARTLifecycle", "resource=" + title + " lifecycle=onCreate-return");
    }

    /** Releases the fixture worker once the host delivers Activity destruction. */
    @Override protected void onDestroy() {
        super.onDestroy();
        if (releaseOnDestroy) shutdown.countDown();
        Log.i("ARTLifecycle", "lifecycle=onDestroy");
    }

    /** Checks that the same instance receives onResume after onCreate returns. */
    @Override protected void onResume() {
        super.onResume();
        if (!created) throw new AssertionError("onResume preceded successful onCreate");
        Log.i("ARTLifecycle", "lifecycle=onResume");
    }

    /** Checks Android libcore file and environment operations through the ART product entry. */
    private void checkLibcore() {
        final String key = "WINAPK_T03_ENV";
        try {
            int pid = android.os.Process.myPid();
            if (pid <= 0 || pid != Os.getpid()) throw new AssertionError("Android process ID");
            String permission = android.Manifest.permission.INTERNET;
            if (checkSelfPermission(permission) != getPackageManager().checkPermission(permission, getPackageName())) {
                throw new AssertionError("self permission check");
            }
            Os.setenv(key, "界", true);
            Os.setenv(key, "changed", false);
            if (!"界".equals(Os.getenv(key))) throw new AssertionError("setenv overwrite or UTF-16");
            Os.setenv(key, "", true);
            Os.setenv(key, "changed", false);
            if (!"".equals(Os.getenv(key))) throw new AssertionError("empty environment value");
            try {
                Os.setenv(key + "=bad", "x", true);
                throw new AssertionError("setenv accepted an invalid name");
            } catch (ErrnoException e) {
                if (e.errno != OsConstants.EINVAL) throw e;
            }

            File directory = new File(getCacheDir(), "T03-目录");
            if (!directory.isDirectory() && !directory.mkdir()) throw new AssertionError("mkdir");
            File file = new File(directory, "test.dat");
            try (RandomAccessFile handle = new RandomAccessFile(file, "rw")) {
                long target = 1L << 33;
                if (Os.lseek(handle.getFD(), target, OsConstants.SEEK_SET) != target ||
                        Os.lseek(handle.getFD(), -3, OsConstants.SEEK_CUR) != target - 3 ||
                        Os.lseek(handle.getFD(), 0, OsConstants.SEEK_END) != 0) {
                    throw new AssertionError("lseek position");
                }
                try {
                    Os.lseek(handle.getFD(), 0, -1);
                    throw new AssertionError("lseek accepted an invalid origin");
                } catch (ErrnoException e) {
                    if (e.errno != OsConstants.EINVAL) throw e;
                }
                handle.write(new byte[] { 42, 43 });
            }
            try (FileInputStream input = new FileInputStream(file)) {
                if (input.available() != 2 || input.read() != 42 || input.available() != 1) {
                    throw new AssertionError("FileInputStream.available");
                }
            }
            try {
                Os.remove(directory.getPath());
                throw new AssertionError("remove deleted a non-empty directory");
            } catch (ErrnoException e) {
                if (e.errno != OsConstants.ENOTEMPTY) throw e;
            }
            File target = new File(directory, "renamed.dat");
            if (!target.exists() && !target.createNewFile()) throw new AssertionError("create replacement target");
            if (!file.renameTo(target) || file.exists() || !target.isFile() || file.renameTo(target)) {
                throw new AssertionError("File.renameTo");
            }
            if (!target.delete() || !directory.delete() || target.delete()) throw new AssertionError("File.delete");
            Log.i("ARTLifecycle", "T03 libcore PASS");
        } catch (IOException | ErrnoException e) {
            throw new AssertionError("libcore operation failed", e);
        }
    }
}
