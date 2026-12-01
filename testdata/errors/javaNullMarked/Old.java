import org.jspecify.nullness.NullMarked;

// jSpecify's annotations before its 1.0 release, of another package.
@NullMarked
public class Old {
    public static String s() { return ""; }
    public static void take(String s) {}
}
