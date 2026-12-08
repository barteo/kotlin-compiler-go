public sealed abstract class Base permits Sub1, Sub2 {
    public static Base provide() { return new Sub1(); }
}
