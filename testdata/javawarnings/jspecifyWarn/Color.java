import org.jspecify.annotations.*;

public enum Color {
    RED, GREEN;

    public static @Nullable Color nullable() { return null; }
}
