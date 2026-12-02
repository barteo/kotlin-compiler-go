package p;

import org.jspecify.annotations.NonNull;

public class FileProvider extends Provider {
    @Override
    public String insert(@NonNull String uri, @NonNull String values) {
        return "inserted";
    }

    @Override
    public int update(@NonNull String uri, @NonNull String values, @NonNull String selection) {
        return 1;
    }
}
