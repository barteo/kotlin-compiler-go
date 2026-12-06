import org.jspecify.annotations.*;
public class U<T, O extends Object, N extends @Nullable Object, X extends @NullnessUnspecified Object> {
    @NullMarked public void t(T t) {}
    @NullMarked public void o(O t) {}
    @NullMarked public void n(N t) {}
    @NullMarked public void x(X t) {}
    @NullMarked public <E> void e(E e) {}
}
