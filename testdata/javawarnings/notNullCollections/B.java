import java.util.List;
import java.util.Map;
import org.jetbrains.annotations.NotNull;
import org.jetbrains.annotations.Nullable;

public class B {
    public @NotNull List<String> list() { return null; }
    public @NotNull Map<String, Integer> getMap() { return null; }
    public @NotNull List<String> field = null;
    public @Nullable List<String> nullable() { return null; }
    public List<String> plain() { return null; }
    public void take(@NotNull List<String> l) {}
}

