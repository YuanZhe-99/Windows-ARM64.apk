import java.lang.reflect.Method;

/** Exercises the existing Windows ELF/JNI bridge against a real ART class loader. */
public final class ArtGuestJniProbe {
    /** Loads the T09 libraries with the supplied APK's class loader and invokes native methods. */
    public static void main(String[] args) throws Exception {
        ClassLoader framework = ArtGuestJniProbe.class.getClassLoader();
        ClassLoader app = (ClassLoader) Class.forName("dalvik.system.PathClassLoader")
                .getConstructor(String.class, ClassLoader.class).newInstance("fixture.apk", framework);
        Class<?> activity = Class.forName("org.winapk.fixture.jni.MainActivity", false, app);
        Class<?> bridge = Class.forName("com.macapk.loader.GuestNativeLoader");
        Method load = bridge.getDeclaredMethod("openNative", ClassLoader.class, String.class);
        Method bind = bridge.getDeclaredMethod("bindNative", Class.class);
        load.setAccessible(true);
        bind.setAccessible(true);
        load.invoke(null, app, "libhello.so");
        load.invoke(null, app, "libhello.so");
        bind.invoke(null, activity);
        Method calls = activity.getDeclaredMethod("loadCount");
        calls.setAccessible(true);
        Method value = activity.getDeclaredMethod("nativeValue", int.class);
        value.setAccessible(true);
        if (!Integer.valueOf(1).equals(calls.invoke(null)) || !Integer.valueOf(43).equals(value.invoke(null, 1))) {
            throw new AssertionError("Guest JNI load count or export result differed");
        }
        System.out.println("elf.jni.load-count=1 value=43");
    }
}
