@NonNullApi
public interface Provider<T> {
    T get();
    void set(T x);
    T getSet(T x);
}
