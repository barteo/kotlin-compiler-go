import org.jetbrains.annotations.NotNull;
import org.jetbrains.annotations.Nullable;

public class TU<T> {
    public JavaBox<@NotNull String> notNullArg;
    public JavaBox<@Nullable String> nullableArg;
    public JavaBox<JavaBox<@Nullable String>> nested;
    public static JavaBox<? extends @Nullable String> nullableWild() { return null; }
    public static void take(JavaBox<@NotNull String> b) {}
    public static String @Nullable [] nullableArray() { return null; }
    public @NotNull T [] notNullElements() { return null; }
}
