import androidx.annotation.RecentlyNonNull;
import androidx.annotation.RecentlyNullable;
public class Base {
    @RecentlyNullable public String get() { return null; }
    @RecentlyNonNull public String nn() { return ""; }
    public void put(@RecentlyNonNull String s) {}
    public void putN(@RecentlyNullable String s) {}
    public String plain() { return ""; }
}
