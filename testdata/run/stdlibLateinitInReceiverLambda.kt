class Handler {
    private lateinit var config: String

    fun load(value: String) {
        config = value
    }

    fun state(): String = runCatching { if (::config.isInitialized) config else "unset" }.getOrThrow()

    fun loadOnce(value: String): String =
        run {
            if (!::config.isInitialized) {
                load(value)
            }
            config
        }

    fun otherState(other: Handler): String = with(other) { if (::config.isInitialized) config else "other unset" }
}

fun main() {
    val a = Handler()
    val b = Handler()
    println(a.state())
    println(a.loadOnce("first"))
    println(a.loadOnce("second"))
    println(a.otherState(b))
    b.load("b")
    println(a.otherState(b))
    println(b.otherState(a))
}
