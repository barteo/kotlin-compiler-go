package util;

import java.util.Arrays;
import java.util.List;
import java.util.Map;
import java.util.function.Consumer;

// Arrays in type arguments, Array<(out) Object!>! to Kotlin, which take
// arrays of subtypes where the argument is covariant, as in a List.
public class Batch {
    public static int run(List<Object[]> rows) {
        int n = 0;
        for (Object[] row : rows) {
            n += row.length;
        }
        return n;
    }

    public static String names(List<CharSequence[]> rows) {
        StringBuilder sb = new StringBuilder();
        for (CharSequence[] row : rows) {
            sb.append(Arrays.toString(row));
        }
        return sb.toString();
    }

    public static int grid(List<Object[][]> rows) {
        return rows.get(0)[0].length;
    }

    public static int sizes(Map<String, Object[]> m) {
        return m.get("a").length;
    }

    public static void each(Consumer<Object[]> c) {
        c.accept(new Object[] {"x", 1});
    }
}
