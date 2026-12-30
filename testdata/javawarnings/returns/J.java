import androidx.annotation.RecentlyNonNull;
import androidx.annotation.RecentlyNullable;

public class J {
    @RecentlyNullable public static String nullable() { return null; }
    @RecentlyNonNull public static String notNull() { return ""; }
    @RecentlyNullable public static Pair nullablePair() { return null; }
    public static void take(@RecentlyNonNull String s) {}

    public static class Pair {
        public String component1() { return ""; }
    }
}
