import javax.annotation.ParametersAreNonnullByDefault;

@ParametersAreNonnullByDefault
public class J {
    @MaybeNull public String maybe() { return null; }
    @javax.annotation.CheckForNull public String strict() { return null; }

    public void take(J byDefault, @NeverNull J nn) {}
}
