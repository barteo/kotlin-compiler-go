import androidx.annotation.RecentlyNonNull;
import androidx.annotation.RecentlyNullable;

public class A<T> {
    @RecentlyNullable public String field = null;
    @RecentlyNullable public String foo(@RecentlyNonNull String x) { return ""; }
    @RecentlyNonNull public String bar() { return ""; }
    @RecentlyNullable public T baz(@RecentlyNonNull T x) { return x; }
}
