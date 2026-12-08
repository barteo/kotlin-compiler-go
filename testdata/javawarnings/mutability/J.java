import java.util.List;
import java.util.Map;
import java.util.function.Consumer;
import org.jetbrains.annotations.*;

public class J {
    @Unmodifiable public static List<String> unmodifiable() { return null; }
    public static @UnmodifiableView List<String> view() { return null; }
    @ReadOnly public static Map<String, String> readOnlyMap() { return null; }
    @kotlin.annotations.jvm.ReadOnly public List<String> kotlinReadOnly() { return null; }
    @Unmodifiable public List<String> field = null;
    public static void consume(Consumer<@Unmodifiable List<String>> c) {}
    @Mutable public static List<String> mutable() { return null; }
    public static void takeMutable(@Mutable List<String> l) {}
    public List<String> plain() { return null; }
}
