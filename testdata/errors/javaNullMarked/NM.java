import org.jspecify.annotations.NullMarked;
import org.jspecify.annotations.NullUnmarked;
import org.jspecify.annotations.Nullable;
import org.jspecify.annotations.NullnessUnspecified;

@NullMarked
public class NM<T> {
    public String s;
    public @Nullable String n;
    public @NullnessUnspecified String u;
    public NM<T> self() { return this; }
    public T get() { return null; }
    public void put(T t) {}
    @NullUnmarked public void putUnmarked(T t) {}
    @NullUnmarked public String unmarked() { return null; }
    @NullMarked @NullUnmarked public String conflict() { return null; }
    public static <E> E id(E e) { return e; }
    public static NM raw() { return null; }
    @NullUnmarked public static NM<? super String> lower() { return null; }
    @Override public boolean equals(Object o) { return false; }

    public static class Nested {
        public String s() { return ""; }
    }
}
