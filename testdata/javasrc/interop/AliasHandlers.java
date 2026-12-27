package interop;

public class AliasHandlers extends KotlinAliasHandlers {
    public Entry entry() { return new Entry("alias"); }
    public Slot slot() { return new Slot(); }
}
