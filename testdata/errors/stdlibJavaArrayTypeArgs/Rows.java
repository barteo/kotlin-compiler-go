import java.util.List;
import java.util.function.Consumer;
import java.util.function.Supplier;

public class Rows {
    public static int run(List<Object[]> rows) { return rows.size(); }
    public static int names(List<CharSequence[]> rows) { return rows.size(); }
    public static void each(Consumer<Object[]> c) {}
    public static void make(Supplier<Object[]> s) {}
}
