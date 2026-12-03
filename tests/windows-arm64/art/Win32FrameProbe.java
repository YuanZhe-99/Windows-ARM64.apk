import com.macapk.loader.MetalSurfaceCallbacks;
import com.macapk.loader.NativeCocoa;
import java.util.Arrays;

/** Sends an application-owned ARGB pattern through the actual Win32 presenter. */
public final class Win32FrameProbe implements MetalSurfaceCallbacks {
    private int[] pixels;
    private int width;
    private int height;

    /** Rebuilds the known pixel pattern at each new window size. */
    @Override public void macapkSurfaceChanged(int width, int height) {
        this.width = width;
        this.height = height;
        pixels = new int[width * height];
        Arrays.fill(pixels, 0xff2468ac);
        pixels[pixels.length - 1] = 0xffac6824;
    }

    /** Sends the current pattern to the product HWND or shared frame mapping. */
    @Override public void macapkDrawFrame() {
        if (pixels != null) NativeCocoa.presentBitmap(pixels, width, height);
    }

    /** Runs the Win32 window loop until the controller closes the window. */
    public static void main(String[] args) {
        if (!NativeCocoa.init()) throw new AssertionError("Win32 initialization failed");
        NativeCocoa.setPhoneSize(160, 120);
        long window = NativeCocoa.createWindow(args[0]);
        long view = NativeCocoa.createMetalSurfaceView(160, 120);
        if (window == 0 || view == 0) throw new AssertionError("Win32 window or view failed");
        NativeCocoa.setContentView(window, view);
        NativeCocoa.setRenderer(view, new Win32FrameProbe());
        NativeCocoa.showWindow(window);
        NativeCocoa.runLoop();
        System.out.println("win32.window.closed=PASS");
    }
}
