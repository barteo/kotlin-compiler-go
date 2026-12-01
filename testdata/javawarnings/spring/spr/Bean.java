package spr;

public class Bean {
    public String name = "";
    @Nullable public String nickname;

    public String getName() { return name; }
    public void setName(String name) { this.name = name; }
    @Nullable public String find(String key, @Nullable String fallback) { return null; }
    public java.util.List<String> all() { return null; }
}
