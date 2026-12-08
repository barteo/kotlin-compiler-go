import androidx.annotation.RecentlyNonNull;
import androidx.annotation.RecentlyNullable;
import javax.annotation.CheckForNull;
import javax.annotation.Nonnull;
import org.jetbrains.annotations.NotNull;
import org.jetbrains.annotations.Nullable;

public class A {
    @CheckForNull public String checkForNull() { return null; }
    public void nonnull(@Nonnull String s) {}
    @Nullable public String jbNullable() { return null; }
    @NotNull public String jbNotNull() { return ""; }
    @RecentlyNullable public String recentlyNullable() { return null; }
    @RecentlyNonNull public String recentlyNonNull() { return ""; }
}
