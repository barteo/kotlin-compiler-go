import java.util.*;
import org.jspecify.annotations.*;

@NullMarked
public class M {
    public static List<@Nullable String> nullables() { return null; }
    public static Map<String, @Nullable String> map() { return null; }
    public static @Nullable String[] arr() { return null; }
    public static List<String> strings() { return null; }
}
