import java.util.List;
import org.jetbrains.annotations.*;

public class J {
    @Unmodifiable public static List<String> foo() { return null; }
    @Unmodifiable public List<String> field = null;
    public @Unmodifiable List<String> inherited() { return null; }
    public @Mutable List<String> mutable() { return null; }
}
