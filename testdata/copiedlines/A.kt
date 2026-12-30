package l

inline fun later(crossinline f: () -> Int): () -> Int = {
    val y = 1
    f() + y
}

inline fun obj(crossinline f: () -> Int) = object : Runnable {
    override fun run() {
        println(f())
    }
}

inline fun deferred(crossinline f: () -> Int): suspend () -> Int = {
    val y = 2
    f() * y
}
