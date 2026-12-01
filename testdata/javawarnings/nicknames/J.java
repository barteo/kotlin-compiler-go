public class J {
    @MaybeNull public static Integer staticN;
    @NeverNull public static J staticNN;
    public static J staticJ;
    @MaybeNull public String field;

    public J() {}
    public J(@NeverNull J nn) {}

    @MaybeNull public String maybe() { return null; }
    @NeverNull public String never() { return ""; }
    public String plain() { return ""; }
    // A strict annotation decides the type, and only errors.
    @MaybeNull @javax.annotation.Nonnull public String strict() { return ""; }

    public void take(@NeverNull J nn, @MaybeNull J n, J j) {}
}
