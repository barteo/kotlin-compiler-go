import java.util.*;
public interface A<T> {
    <E extends CharSequence> E foo(T x, List<? extends T> y);
}

