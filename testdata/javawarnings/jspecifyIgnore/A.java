import org.jspecify.annotations.*;

@NullMarked
public class A {
    public @Nullable String nullable() { return null; }

    public @NonNull String nonNull() { return ""; }

    public String marked() { return ""; }

    public void take(String marked, @NonNull String nonNull) {}
}
