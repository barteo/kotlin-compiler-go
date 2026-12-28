import kotlin.jvm.PurelyImplements;

// Names a type it doesn't implement in Java, which it then is a subtype
// of all the same.
@PurelyImplements("kotlin.Comparable")
public class Bare<T> {
    public void put(T t) {}
}
