import org.jspecify.annotations.NonNull;
import org.jspecify.annotations.Nullable;

public class JS {
    // jSpecify's annotations are type annotations: on an array type, written
    // before it, they annotate its element, as javac writes them.
    public static @Nullable String [] nullableElements() { return null; }
    public static void nullableVarargs(@Nullable String... a) {}
    public static void nullableVarargArray(String @Nullable ... a) {}
    public static void notNullVarargs(@NonNull String... a) {}
}
