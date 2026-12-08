import java.util.List;
import java.util.Map;

@NonNullApi
public class A {
    public String foo(String x) { return ""; }
    public @NullableApi String bar() { return ""; }
    public @NullableApi List<String> nullableList() { return null; }
    public List<@NullableApi String> nullableElems() { return null; }
    public @NullableApi List<@NonNullApi String> nullableListOfNonNull() { return null; }
    public Map<String, @MaybeNull Integer> map() { return null; }
    public String[] array() { return null; }
    public void takeMap(Map<String, Integer> m) {}
}
