public class Box<T> {
    public Box(T b) { a = b; }
    public T a;
    public Box<? extends T> narrow(Box<? extends T> b) { return b; }
}
