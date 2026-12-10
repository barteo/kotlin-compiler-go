import java.util.List;

public class Generic<T extends Generic> {
    public static Generic create() { return null; }
    public List<String> getFoo() { return null; }
    public T getChild() { return null; }
    public List<Generic> getChildren() { return null; }
}
