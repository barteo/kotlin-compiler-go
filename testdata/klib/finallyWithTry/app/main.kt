import java.io.Closeable
import lib.closing
import lib.useOld

class Res(val name: String) : Closeable {
    override fun close() {
        println("close $name")
    }
}

class Bad(val name: String) : Closeable {
    override fun close() {
        throw IllegalStateException("close $name")
    }
}

fun find(names: List<String>): String {
    for (n in names) {
        Res(n).useOld { if (it.name == "b") return it.name }
    }
    return "none"
}

fun findBad(names: List<String>): String {
    for (n in names) {
        Bad(n).closing { if (it.name == "b") return it.name }
    }
    return "none"
}

fun loop() {
    for (n in listOf("x", "y", "z")) {
        Res(n).useOld {
            if (it.name == "x") continue
            if (it.name == "z") break
            println("body ${it.name}")
        }
    }
    for (n in listOf("p", "q")) {
        Bad(n).closing {
            if (it.name == "p") continue
            break
        }
    }
}

fun main() {
    println(find(listOf("a", "b", "c")))
    println(findBad(listOf("a", "b", "c")))
    loop()
    println(Res("n").useOld { it.name.length })
    val none: Res? = null
    println(none.closing { "null" })
    try {
        Bad("t").useOld { throw RuntimeException("body") }
    } catch (e: RuntimeException) {
        println("${e.message} suppressed ${e.suppressed.map { it.message }}")
    }
}
