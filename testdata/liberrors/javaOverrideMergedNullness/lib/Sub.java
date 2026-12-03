package p;

import javax.annotation.Nullable;
import org.jetbrains.annotations.NotNull;
import org.jspecify.annotations.NonNull;

public abstract class Sub extends Base {
    public abstract String f(@NotNull String x);

    public abstract String k(@Nullable String x);

    public abstract String j(@NonNull String x);

    @Nullable
    public abstract String g();

    @NotNull
    public abstract String h();

    public abstract String n(String x);
}
