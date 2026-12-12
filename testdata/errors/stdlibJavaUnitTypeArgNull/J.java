import org.jetbrains.annotations.*;

public class J<T> {
    @Nullable
    public T getValue1() { return null; }
    public void setValue1(T value) { }

    @NotNull
    public T getValue2() { return null; }
    public void setValue2(T value) { }

    public T getValue3() { return null; }
    public void setValue3(T value) { }
}
