suspend fun one(): Int = 1

suspend fun withDefault(x: Int = one()) = x // ERROR suspend function call in default parameter value is unsupported
fun plain(x: Int = one()) = x // ERROR can only be called from a coroutine
