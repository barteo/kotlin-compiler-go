import org.jspecify.annotations.NullMarked;
import org.jspecify.annotations.Nullable;

@NullMarked
public class NB<T extends @Nullable Object> {
    public T get() { return null; }
    public void put(T t) {}
    public static NB<?> star() { return null; }
    public static <T extends @Nullable Object> NB<T> make() { return null; }
}
