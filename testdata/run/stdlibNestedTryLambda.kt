// A lambda that returns a value early and ends with a generic call whose
// lambda is a try: the call's T is inferred with the early value.
sealed interface Out<out T> {
    data class Ok<T>(val v: T) : Out<T>
    data class Bad(val why: String) : Out<Nothing>
}

class Boom : RuntimeException("boom")

fun <T> within(n: Int, f: () -> T): T = f()
fun <T> fetch(n: Int, f: (Int) -> Out<T>): Out<T> = f(n)

fun load(n: Int): Out<Unit> = fetch(n) { k ->
    if (k == 4) return@fetch Out.Bad("size")
    within(k) {
        try {
            if (k == 3) return@within Out.Bad("three")
            if (k == 2) throw Boom()
            Out.Ok(Unit)
        } catch (e: Boom) {
            Out.Bad(e.message ?: "")
        }
    }
}

fun simple(n: Int): Out<Int> {
    return fetch(n) { k ->
        if (k < 0) return@fetch Out.Bad("negative")
        within(k) { try { Out.Ok(k * 2) } finally { println("done $k") } }
    }
}

fun list(n: Int): List<Any> = within(n) {
    if (n == 0) return@within emptyList()
    within(n) { try { listOf(n, "x") } catch (e: Boom) { emptyList() } }
}

fun main() {
    for (n in 1..4) println(load(n))
    println(simple(5)); println(simple(-1))
    println(list(0)); println(list(1))
}
