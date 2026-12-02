import javax.annotation.Nonnull;

// Values of types Kotlin sees as platform types, which may be null.
public class Source {
    public static Color color() { return Color.RED; }
    public static Boolean flag() { return true; }
    @Nonnull public static Color nonNull() { return Color.RED; }
}
