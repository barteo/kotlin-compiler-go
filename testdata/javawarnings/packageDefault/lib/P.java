package lib;

import javax.annotation.CheckForNull;

public class P {
    public String result() { return ""; }
    public void take(String s, @CheckForNull String n) {}

    public static class Nested {
        public void take(String s) {}
    }
}
