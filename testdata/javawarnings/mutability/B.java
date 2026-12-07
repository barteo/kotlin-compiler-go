import java.util.List;
import org.jetbrains.annotations.Unmodifiable;

public class B<T extends @Unmodifiable List<String>> extends J {
    public T getT() { return null; }
    @Override public List<String> kotlinReadOnly() { return null; }
}
