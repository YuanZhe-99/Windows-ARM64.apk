/** Tests the same Windows PE JNI functions under ART and the translated JVM. */
public final class DexJniSemantics {
    /** Checks mixed native arguments and reference identity across a Java GC request. */
    private static native long mixed(int first, long second, double third, float fourth);

    /** Requests collection while JNI references are live on the native stack. */
    private static void collect() {
        Runtime.getRuntime().gc();
    }

    /** Returns a stable result after collection and the native identity checks. */
    private static int callback(int value) {
        return value * 3 + 1;
    }

    /** Loads the DLL on HotSpot and prints the fixture result. */
    public static void main(String[] args) throws ReflectiveOperationException {
        // Use the host VM's PE loader in this standalone ABI fixture.
        if (args.length != 0) System.class.getMethod("load", String.class).invoke(null, args[0]);
        System.out.println("jni=" + mixed(-7, 0x100000004L, -2.5, 1.25f));
    }
}
