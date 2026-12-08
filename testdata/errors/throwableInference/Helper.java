public class Helper {
    public static <T, E extends Throwable> T compute(Computable<T, E> action) throws E {
        return action.compute();
    }

    public static <T, E extends Exception> T computeException(Computable<T, E> action) throws E {
        return action.compute();
    }

    public static <T, E extends Number> T computeNumber(Supplier<T, E> action) {
        return null;
    }

    public static <E extends Throwable> E create() {
        return null;
    }

    public static <T, E extends Throwable> Computable<T, E> wrap(Computable<T, E> action) {
        return action;
    }

    public interface Supplier<T, E> {
        T get();
    }
}
