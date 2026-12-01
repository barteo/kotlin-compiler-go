// Its methods override Base's, whose nullability kotlinc merges with
// theirs: where the two differ, kc doesn't warn.
@NullableApi
public class Sub extends Base {
    @Override public String foo(String x) { return ""; }
}
