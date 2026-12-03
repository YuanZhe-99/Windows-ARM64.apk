import java.lang.reflect.InvocationTargetException;
import java.io.ByteArrayOutputStream;
import java.io.File;
import java.io.FileInputStream;
import java.io.FileNotFoundException;
import java.io.InputStream;
import java.nio.MappedByteBuffer;
import java.nio.channels.FileChannel;
import java.security.MessageDigest;
import java.util.Map;
import java.util.zip.ZipFile;

/** Records the first class-linking and construction results for the real APK and its framework. */
public final class ApkFrameworkProbe {
    /** Reports the original loader error without losing the failed dependency name. */
    private static void report(String phase, Throwable error) {
        Throwable cause = error instanceof InvocationTargetException && error.getCause() != null
                ? error.getCause() : error;
        System.out.println(phase + "=" + cause.getClass().getName() + ":" + cause.getMessage());
        while (cause.getCause() != null && cause != cause.getCause()) {
            cause = cause.getCause();
            System.out.println(phase + ".cause=" + cause.getClass().getName() + ":" + cause.getMessage());
        }
    }

    /** Loads or constructs a class from the fixture without replacing Android framework classes. */
    private static void inspect(String phase, String name, ClassLoader loader, boolean initialize, boolean construct) {
        try {
            Class<?> type = Class.forName(name, initialize, loader);
            if (construct) type.getDeclaredConstructor().newInstance();
            System.out.println(phase + (type.getClassLoader() == loader ? "=PASS" : "=INHERITED"));
        } catch (ReflectiveOperationException | LinkageError error) {
            report(phase, error);
        }
    }

    /** Parses the actual APK resources with the existing Mac.apk resource reader. */
    private static void resources(String apk) {
        try (ZipFile file = new ZipFile(apk);
             InputStream input = file.getInputStream(file.getEntry("resources.arsc"))) {
            ByteArrayOutputStream contents = new ByteArrayOutputStream();
            byte[] buffer = new byte[4096];
            for (int read; (read = input.read(buffer)) != -1;) contents.write(buffer, 0, read);
            Class<?> reader = Class.forName("com.macapk.loader.ArscReader");
            Object result = reader.getMethod("parse", byte[].class).invoke(null, (Object) contents.toByteArray());
            Map<?, ?> packages = (Map<?, ?>) reader.getMethod("packageNames").invoke(result);
            System.out.println("apk.resources.package=" + packages.get(0x7f));
        } catch (Exception | LinkageError error) {
            report("apk.resources", error);
        }
    }

    /** Discovers the launch Activity from the existing binary manifest reader. */
    private static String launchActivity(String apk) throws ReflectiveOperationException {
        Class<?> manifest = Class.forName("com.macapk.loader.Manifest");
        Object value = manifest.getMethod("parse", File.class, String.class).invoke(null, new File(""), apk);
        String launcher = (String) manifest.getField("launchableActivity").get(value);
        System.out.println("apk.manifest.activity=" + launcher);
        return launcher;
    }

    /** Verifies that a missing Unicode APK path raises a Java file error. */
    private static void missingApk(String apk) throws java.io.IOException {
        try (ZipFile ignored = new ZipFile(apk + ".missing")) {
            System.out.println("apk.missing=OPENED");
        } catch (FileNotFoundException expected) {
            System.out.println("apk.missing=FileNotFoundException");
        }
    }

    /** Verifies the APK signature through Windows-backed read-only Java NIO mapping. */
    private static void mapApk(String apk) throws java.io.IOException {
        MappedByteBuffer bytes;
        try (FileInputStream file = new FileInputStream(apk)) {
            FileChannel channel = file.getChannel();
            bytes = channel.map(FileChannel.MapMode.READ_ONLY, 1, 3);
        }
        int signatureTail = ((bytes.get() & 255) << 16) | ((bytes.get() & 255) << 8) | (bytes.get() & 255);
        System.out.println("apk.nio.signature.tail=" + Integer.toHexString(signatureTail));
    }

    /** Exercises the Android boot security provider against a known SHA-256 value. */
    private static void cryptoProvider() throws Exception {
        MessageDigest hash = MessageDigest.getInstance("SHA-256", "AndroidOpenSSL");
        byte[] bytes = hash.digest(new byte[]{'a', 'b', 'c'});
        StringBuilder hex = new StringBuilder(64);
        final String digits = "0123456789abcdef";
        for (byte value : bytes) hex.append(digits.charAt((value & 255) >>> 4)).append(digits.charAt(value & 15));
        System.out.println("apk.crypto.sha256=" + hex);
    }

    /** Calls the current framework bootstrap to identify its first failed dependency. */
    private static void boot(String apk) {
        try {
            System.setProperty("winapk.art.bootstrap", "true");
            Class<?> boot = Class.forName("com.macapk.loader.Boot");
            boot.getMethod("run", String.class, String.class, String.class, String.class)
                    .invoke(null, apk, "fixture.apk", ".macapk-code", "");
            System.out.println("framework.boot.run=RETURNED");
        } catch (ReflectiveOperationException | LinkageError error) {
            report("framework.boot.run", error);
        }
    }

    /** Exercises framework boot and a source-owned APK's Activity class. */
    public static void main(String[] args) throws Exception {
        ClassLoader framework = ApkFrameworkProbe.class.getClassLoader();
        if (Boolean.getBoolean("winart.probe.boot")) {
            inspect("awt.link", "java.awt.GraphicsEnvironment", framework, false, false);
        }
        inspect("framework.boot.link", "com.macapk.loader.Boot", framework, false, false);
        inspect("framework.resources.link", "android.content.res.Resources", framework, false, false);
        inspect("framework.activity.link", "android.app.Activity", framework, false, false);
        String activity = launchActivity(args[0]);
        ClassLoader app = (ClassLoader) Class.forName("dalvik.system.PathClassLoader")
                .getConstructor(String.class, ClassLoader.class).newInstance("fixture.apk", framework);
        inspect("apk.activity.link", activity, app, false, false);
        inspect("apk.activity.construct", activity, app, true, true);
        resources(args[0]);
        missingApk(args[0]);
        mapApk(args[0]);
        cryptoProvider();
        if (Boolean.getBoolean("winart.probe.boot")) boot(args[0]);
    }
}
