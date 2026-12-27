package interop;

public class FnHandlers extends KotlinFnHandlers {
    public Entry entry() { return new Entry("fn"); }
    public Slot slot() { return new Slot(); }
}
