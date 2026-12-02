import org.chromium.build.annotations.*;

@NullMarked
public interface MarkedInterface {
    String produce();

    void consume(String arg);
}
