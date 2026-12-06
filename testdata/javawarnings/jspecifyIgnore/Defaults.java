import javax.annotation.ParametersAreNonnullByDefault;

@ParametersAreNonnullByDefault
public class Defaults {
    public void take(String byDefault) {}

    public void strict(@javax.annotation.Nonnull String nn) {}
}
