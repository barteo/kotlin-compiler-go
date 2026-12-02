import java.util.List;

public interface JI {
    <C> List<C> foo();

    <D> D baz();

    String plain();
}
