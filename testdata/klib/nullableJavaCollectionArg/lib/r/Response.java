package r;

import javax.annotation.Nullable;

public final class Response<T> {
    private final @Nullable T body;

    private Response(@Nullable T body) {
        this.body = body;
    }

    public static <T> Response<T> success(@Nullable T body) {
        return new Response<>(body);
    }

    public static <T> Response<T> success(int code, @Nullable T body) {
        return new Response<>(body);
    }

    public @Nullable T body() {
        return body;
    }
}
