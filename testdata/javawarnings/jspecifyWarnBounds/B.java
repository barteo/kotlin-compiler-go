import org.jspecify.annotations.*;
@NullMarked
public class B<T, N extends @Nullable Object, U extends @NullnessUnspecified Object, S extends CharSequence> {
    public void foo(T t) {}
    public void n(N t) {}
    public void u(U t) {}
    public void s(S t) {}
    public <E> void bar(E e) {}
    public <E extends @Nullable Object> void nbar(E e) {}
    public T get() { return null; }
}
