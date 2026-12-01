import org.jspecify.annotations.NonNull;
import org.jspecify.annotations.Nullable;

public class TU<T> {
    public JavaBox<@NonNull String> notNullArg;
    public JavaBox<@Nullable String> nullableArg;
    public JavaBox<JavaBox<@Nullable String>> nested;
    public static JavaBox<? extends @Nullable String> nullableWild() { return null; }
    public static void take(JavaBox<@NonNull String> b) {}
    public static String @Nullable [] nullableArray() { return null; }
    public static @Nullable String [] nullableElements() { return null; }
    public static void notNullVarargs(@NonNull String... a) {}

    public class Inner<U> {
        public JavaBox<@Nullable U> inner;
    }
}
