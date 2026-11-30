import org.jetbrains.annotations.NotNull;
import org.jetbrains.annotations.Nullable;

public class M {
    public static <T extends @Nullable Object> String nb(JavaBox<T> a) { return "nb"; }
    public static <T extends @NotNull Object> String nn(JavaBox<T> a) { return "nn"; }
}
