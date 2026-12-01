import org.jspecify.annotations.NullMarked;
import org.jspecify.annotations.Nullable;

@NullMarked
public class NB<T extends @Nullable Object> {
    public T get() { return null; }
}
