// In a class with a companion object, a call whose arguments don't fit an extension of the companion is a top-level function's.
class Calls {
    fun <T> run(work: () -> T): T {
        val r = runCatching(work)
        return r.getOrThrow()
    }

    companion object {
        const val X = 1
    }
}

class Engine<T>(val work: () -> T) : Runnable {
    var out: Any? = null

    override fun run() {
        val r = try {
            runCatching(work)
        } finally {
            print("ran ")
        }
        out = r.getOrNull()
    }

    companion object {
        const val NEW = 1
    }
}

fun main() {
    println(Calls().run { 4 })
    for (e in listOf(Engine { "s" }, Engine<Int> { error("no") })) {
        e.run()
        println(e.out)
    }
}
