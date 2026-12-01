import java.util.List;
import org.jetbrains.annotations.*;

public class A<T> {
    @Nullable
    public String name() { return null; }

    @NotNull
    public String id() { return ""; }

    @Nullable
    public T get() { return null; }

    @Nullable
    public List<String> list() { return null; }
}
