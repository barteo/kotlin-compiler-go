package org.chromium.base;

import org.chromium.build.annotations.NullMarked;
import org.chromium.build.annotations.NullUnmarked;
import org.chromium.build.annotations.Nullable;

@NullMarked
public interface Callback<T extends @Nullable Object> {
    void onResult(T result);

    @NullUnmarked
    static <T extends @Nullable Object> void runNullSafe(@Nullable Callback<T> callback, T object) {
        if (callback != null) callback.onResult(object);
    }
}
