import org.chromium.build.annotations.*;

public class A<T> {
    @Nullable public String field = null;

    @Nullable
    public String foo(String x, @Nullable CharSequence y) {
        return "";
    }

    @NonNull
    public String bar() {
        return "";
    }

    @Nullable
    public T baz(T x) { return x; }

    public @Nullable String[] arrayOfNullable() { return null; }

    public String @Nullable [] nullableArray() { return null; }

    public void take(@NonNull String x) {}
}
