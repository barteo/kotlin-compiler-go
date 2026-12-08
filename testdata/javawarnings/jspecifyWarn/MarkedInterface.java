import org.jspecify.annotations.*;

@NullMarked
public interface MarkedInterface {
    String produce();

    void consume(String arg);
}
