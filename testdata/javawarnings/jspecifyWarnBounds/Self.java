import org.jspecify.annotations.*;

@NullMarked
public class Self<T extends Self<T>> {
    public void foo(T t) {}
}
