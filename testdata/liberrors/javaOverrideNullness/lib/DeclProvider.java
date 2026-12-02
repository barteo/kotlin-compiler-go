package p;

import org.jetbrains.annotations.NotNull;

public class DeclProvider extends Provider {
    @Override
    public String insert(String uri, @NotNull String values) {
        return "inserted";
    }

    @Override
    public int update(String uri, @NotNull String values, String selection) {
        return 1;
    }
}
