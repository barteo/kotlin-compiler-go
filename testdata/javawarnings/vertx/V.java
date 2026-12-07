import io.vertx.codegen.annotations.Nullable;

public class V {
    public @Nullable String maybe() { return null; }
    public String plain() { return ""; }
    public void take(@Nullable String s) {}
}
