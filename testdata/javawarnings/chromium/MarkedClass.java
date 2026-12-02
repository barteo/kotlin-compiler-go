import org.chromium.build.annotations.*;

@NullMarked
public class MarkedClass {
    public String field = "";

    public MarkedClass(String arg) {}

    public String produce() { return ""; }

    public void consume(String arg) {}

    @Nullable
    public String produceNullable() { return null; }

    @NullUnmarked
    public String unmarkedProduce() { return ""; }

    @NullUnmarked
    public void unmarkedConsume(String arg) {}

    public String[] array() { return null; }

    public static class Nested {
        public void consume(String arg) {}
    }
}
