import org.jspecify.annotations.*;
@NullMarked
public class M<T> {
    @NullUnmarked public <E> void e(E e) {}
    @NullUnmarked public <E> void e2(@NonNull E e) {}
    public <E> void e3(E e) {}
    public void t(T t) {}
    @NullUnmarked public void tu(T t) {}
}
