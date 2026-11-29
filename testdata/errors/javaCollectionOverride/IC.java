// A Java collection whose contains(Object) is a contains(String!) to
// Kotlin, which a Kotlin contains(String) overrides.
public interface IC extends java.util.Collection<String> {
    public boolean contains(Object x);
}
