/** Tests five real HotSpot callbacks while a single A64 execution context is suspended. */
public final class X2Reentry {
    private static int callbacks;

    /** Loads the fixture, enters the JIT and verifies a checked fault before teardown. */
    private static native long run(String path);

    /** Resumes the suspended guest on the same thread without exposing a pointer to Java. */
    private static native long enter(long depth);

    /** Invokes another guest activation through JNI after the previous Run has returned. */
    private static long callback(long depth) {
        if (++callbacks > 5 || depth != 5 - callbacks) throw new AssertionError("callback depth");
        if (depth == 2) System.gc();
        return 2 * enter(depth);
    }

    /** Checks reentry, a subsequent managed exception and rejection of a stale activation. */
    public static void main(String[] args) {
        System.load(args[0]);
        if (run(args[1]) != 89 || callbacks != 5) throw new AssertionError("guest result");
        try {
            enter(0);
            throw new AssertionError("stale context");
        } catch (IllegalStateException expected) {
            System.out.println("X2 HotSpot reentry=5 result=89 stale=rejected");
        }
    }
}
