public class J<V extends CharSequence> {
    public static <V extends CharSequence> J<V> make() { return null; }
    public interface Comp<T, E extends Throwable> { T compute() throws E; }
    public static <T, E extends Throwable> T run(Comp<T, E> c) throws E { return c.compute(); }
    public static void take(J<?> j) {}
    public static <V extends CharSequence> V v() { return null; }
}
