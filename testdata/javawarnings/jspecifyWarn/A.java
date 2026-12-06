import org.jspecify.annotations.*;

public class A<T> {
    public @Nullable String field = null;

    public @Nullable String foo(String x, @Nullable CharSequence y) {
        return "";
    }

    public @NonNull String bar() {
        return "";
    }

    public @Nullable T baz(T x) { return x; }

    public @Nullable String[] arrayOfNullable() { return null; }

    public String @Nullable [] nullableArray() { return null; }

    public void take(@NonNull String x) {}
}
