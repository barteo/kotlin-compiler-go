public class J {
    @StrictNull public String strict() { return null; }
    public void take(@IgnoredNonnull J ignored) {}
}
