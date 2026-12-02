package p;

import javax.annotation.Nullable;

public abstract class Provider {
    public abstract @Nullable String insert(String uri, @Nullable String values);

    public abstract int update(String uri, @Nullable String values, @Nullable String selection);
}
