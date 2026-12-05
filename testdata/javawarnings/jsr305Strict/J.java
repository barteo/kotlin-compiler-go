import javax.annotation.ParametersAreNonnullByDefault;

@ParametersAreNonnullByDefault
public class J {
    @MaybeNull public String field;

    @MaybeNull public String maybe() { return null; }
    @NeverNull public String never() { return ""; }
    public String plain() { return ""; }

    public void take(J byDefault, @MaybeNull J n) {}
    // An explicit qualifier comes before the default.
    public void flexible(@javax.annotation.Nonnull(when = javax.annotation.meta.When.UNKNOWN) J j) {}
}
