import java.util.*;

public class A<T extends CharSequence> {
    A<List<T>> foo(T x, Map<String, List<T>> y, HashMap<T, T> z) { return null; }

    void bar(List<Double[]>[][] d) {}
}

