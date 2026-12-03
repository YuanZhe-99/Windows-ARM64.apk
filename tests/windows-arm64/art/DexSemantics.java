public final class DexSemantics {
    private static String order = "";

    private static class Parent {
        static { order += "P"; }
    }

    private static final class Child extends Parent {
        static final int VALUE = initialize();

        private static int initialize() {
            order += "C";
            return 7;
        }
    }

    private static int divide(int left, int right) {
        return left / right;
    }

    public static void main(String[] args) {
        int max = Integer.parseInt("2147483647");
        System.out.println("int_overflow=" + (max + 1));
        long min = Long.parseLong("-9223372036854775808");
        System.out.println("long_division=" + (min / Long.parseLong("-1")));
        String exception = "missing";
        try {
            divide(1, Integer.parseInt("0"));
        } catch (ArithmeticException expected) {
            exception = expected.getClass().getName();
        } finally {
            order += "F";
        }
        System.out.println("exception=" + exception);
        System.out.println("class_value=" + Child.VALUE);
        System.out.println("class_order=" + order);
    }
}
