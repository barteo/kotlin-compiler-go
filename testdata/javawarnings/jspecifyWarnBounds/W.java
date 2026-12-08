import org.jspecify.annotations.*;
import java.util.*;
@NullMarked
public class W {
    public void list(List<@Nullable String> l) {}
    public void list2(List<String> l) {}
    public void map(Map<String, @Nullable List<@Nullable String>> m) {}
    public void unspec(List<@NullnessUnspecified String> l) {}
    public void arr(@Nullable String[] a) {}
    public void sup(Comparator<? super @Nullable String> c) {}
    public static @Nullable String maybe() { return null; }
    public void ext(Collection<? extends @Nullable CharSequence> c) {}
}
