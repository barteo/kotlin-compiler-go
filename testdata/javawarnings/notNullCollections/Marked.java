import java.util.List;
import org.jspecify.annotations.NullMarked;

@NullMarked
public class Marked {
    public List<String> list() { return null; }
    public List<String> field = null;
    public void take(List<String> l) {}
}
