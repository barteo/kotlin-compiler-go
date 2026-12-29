import java.util.List;

// Its overrides inherit the not-null collections of B's.
public class Sub extends B {
    public List<String> list() { return null; }
    public void take(List<String> l) {}
}
