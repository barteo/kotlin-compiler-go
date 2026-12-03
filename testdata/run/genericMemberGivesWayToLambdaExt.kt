// A member whose parameter is the class's type parameter, Comps for a
// Fmt<Comps>, takes no lambda, so f.format { } calls the extension, as
// kotlinx-datetime's Instant.format does.
interface Fmt<T> {
    fun format(value: T): String
}

class Comps {
    var n = 0
    fun set(x: Int) {
        n = x
    }
}

object F : Fmt<Comps> {
    override fun format(value: Comps) = "n=" + value.n
}

fun Fmt<Comps>.format(block: Comps.() -> Unit): String {
    val c = Comps()
    c.block()
    return format(c)
}

fun main() {
    println(F.format { set(7) })
    println(F.format(Comps()))
    val f: Fmt<Comps> = F
    println(f.format { })
}
