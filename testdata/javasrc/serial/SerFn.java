package serial;

import java.io.Serializable;

/** A Java SAM interface that extends Serializable, as Flink's MapFunction does. */
public interface SerFn<T, R> extends Serializable {
    R apply(T value);

    static <T, R> R call(SerFn<T, R> f, T value) {
        return f.apply(value);
    }
}
