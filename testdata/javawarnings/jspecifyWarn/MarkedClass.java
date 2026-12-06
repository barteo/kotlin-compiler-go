import java.util.Map;
import org.jspecify.annotations.*;

@NullMarked
public class MarkedClass {
    public String field = "";

    public MarkedClass(String arg) {}

    public String produce() { return ""; }

    public void consume(String arg) {}

    public @Nullable String produceNullable() { return null; }

    public @NullnessUnspecified String unspecified() { return ""; }

    public void consumeUnspecified(@NullnessUnspecified String arg) {}

    @NullUnmarked
    public String unmarkedProduce() { return ""; }

    @NullUnmarked
    public void unmarkedConsume(String arg) {}

    public static class Nested {
        public void consume(String arg) {}
    }

    public static abstract class Lookup implements Map<String, String> {
        @Override public abstract @NonNull String get(Object key);
    }
}
