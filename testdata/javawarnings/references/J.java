import androidx.annotation.RecentlyNullable;
import androidx.annotation.RecentlyNonNull;
import java.util.List;
import java.util.function.Supplier;

public class J {
    @RecentlyNullable public static String nullable() { return null; }
    @RecentlyNonNull public static String nonNull() { return ""; }
    public static String plain() { return ""; }
    public static void take(@RecentlyNonNull String s) {}
    public static void takeN(@RecentlyNullable String s) {}
    @RecentlyNullable public String inst() { return null; }
    @RecentlyNullable public static String field;
    @RecentlyNullable public static final String CONST = null;
    @RecentlyNullable public static <T> T gen() { return null; }
    @RecentlyNullable public static String over(int x) { return null; }
    public static String over(String x) { return null; }
    public static void sup(Supplier<String> s) {}
    @RecentlyNullable public static String two(@RecentlyNonNull String a, String b) { return null; }
    public J() {}
    @RecentlyNullable public static List<String> list() { return null; }
}
