public sealed class Open permits Open.Sub, Open.Sub2 {
    public Open() {}

    public static final class Sub extends Open {}

    public static non-sealed class Sub2 extends Open {}
}
