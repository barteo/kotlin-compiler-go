import java.util.List;
import java.util.Map;
import org.jetbrains.annotations.*;

public class M {
    @Unmodifiable public static List<String> list() { return null; }
    @Unmodifiable public static Map<String, String> map() { return null; }
    public static void takeMut(@Mutable List<String> l) {}
    public static void takeRo(@Unmodifiable List<String> l) {}
    public void over(@Mutable List<String> l) {}
    public void overRo(@Unmodifiable List<String> l) {}
}
