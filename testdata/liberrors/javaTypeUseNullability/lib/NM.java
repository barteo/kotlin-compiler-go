import org.jspecify.annotations.NullMarked;
import org.jspecify.annotations.NullUnmarked;
import org.jspecify.annotations.Nullable;

@NullMarked
public class NM<T> {
    public String s;
    public T get() { return null; }
    public void put(T t) {}
    @NullUnmarked public void putUnmarked(T t) {}
    public static NM raw() { return null; }
}
