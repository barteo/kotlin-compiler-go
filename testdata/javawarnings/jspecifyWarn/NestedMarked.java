import java.util.List;
import java.util.Map;
import org.jspecify.annotations.*;

@NullMarked
public interface NestedMarked {
    List<String> produce();
    void consume(List<String> arg);
    List<@Nullable String> produceN();
    void consumeN(List<@Nullable String> arg);
    Map<String, List<String>> deep();
    String[] arr();
    void arrIn(String[] a);
    List<? extends String> wild();
}
