package p;

import javax.annotation.Nullable;
import org.jetbrains.annotations.NotNull;

public abstract class Base {
    public abstract String f(@Nullable String x);

    public abstract String k(@NotNull String x);

    public abstract String j(@Nullable String x);

    @NotNull
    public abstract String g();

    @Nullable
    public abstract String h();

    public abstract String n(@Nullable String x);
}
