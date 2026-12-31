import kotlin.jvm.PurelyImplements;

// Purely implements a Kotlin type that isn't a collection.
@PurelyImplements("kotlin.Comparable")
public class Cmp<T> implements Comparable<T> {
    public int compareTo(T o) { return 0; }
}
