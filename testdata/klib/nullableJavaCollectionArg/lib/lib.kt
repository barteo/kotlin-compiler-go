package r

fun <T> wrap(body: T?): Response<T> = Response.success(body)
