package org.chromium.base;

import org.chromium.build.annotations.NullMarked;
import org.chromium.build.annotations.Nullable;

@NullMarked
public class CommandLine {
    public static CommandLine getInstance() { return new CommandLine(); }

    public static void init(String @Nullable [] args) {}

    public boolean hasSwitch(String switchString) { return false; }

    public @Nullable String getSwitchValue(String switchString) { return null; }

    public String getSwitchValue(String switchString, String defaultValue) { return defaultValue; }

    public void appendSwitchWithValue(String switchString, @Nullable String value) {}
}
