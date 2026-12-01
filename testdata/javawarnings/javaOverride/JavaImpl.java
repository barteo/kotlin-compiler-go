// A Java override, of the same nullability: a Kotlin class that extends
// it overrides its methods, not Provider's.
public abstract class JavaImpl<T> implements Provider<T> {
    public abstract T get();
}
