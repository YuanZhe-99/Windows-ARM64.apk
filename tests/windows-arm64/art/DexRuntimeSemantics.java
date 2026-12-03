/** Exercises DEX runtime semantics whose results can be compared across VMs. */
public final class DexRuntimeSemantics {
    /** Supplies an inherited default method for dispatch and reflection. */
    public interface Value {
        /** Returns the fixture value. */
        default int value() { return 42; }
    }

    /** Inherits the default implementation. */
    public static final class Inherited implements Value {}

    /** Records how often the failing initializer runs. */
    private static int attempts;

    /** Fails initialization after recording its first side effect. */
    static final class Broken {
        static final int VALUE = failInitialization();
    }

    /** Records one attempt and throws the initializer's underlying exception. */
    private static int failInitialization() {
        attempts++;
        throw new IllegalStateException("initialization fixture");
    }

    /** Reports the exception exposed by each active use of the failed class. */
    private static String readBroken() {
        try {
            return Integer.toString(Broken.VALUE);
        } catch (LinkageError failure) {
            return failure.getClass().getSimpleName();
        }
    }

    /** Runs a reentrant-monitor handshake and verifies the state after join. */
    private static String monitorAndJoin() throws InterruptedException {
        final Object lock = new Object();
        final int[] state = {0};
        Thread worker = new Thread(() -> {
            synchronized (lock) {
                synchronized (lock) {
                    state[0] = 42;
                    lock.notifyAll();
                }
            }
        });
        synchronized (lock) {
            worker.start();
            while (state[0] == 0) lock.wait();
        }
        worker.join();
        return state[0] + ",alive=" + worker.isAlive();
    }

    /** Emits stable values, exception names and worker exit state. */
    public static void main(String[] args) throws Exception {
        System.out.println("init=" + readBroken() + "," + readBroken() + ",attempts=" + attempts);
        Value value = new Inherited();
        System.out.println("default=" + value.value() + ",reflect=" +
                Value.class.getMethod("value").invoke(value));
        System.out.println("monitor=" + monitorAndJoin());
    }
}
