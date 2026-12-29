// A call's lambdas checked in K2's order: next the one whose input types
// a lambda checked before made known, not the next one written.
fun <A, B, C> g(y: (B) -> C, x: (A) -> B, z: () -> A): C = y(x(z()))
fun <T, R> pipe(sink: (R) -> Unit, map: (T) -> R, src: () -> T) = sink(map(src()))
fun <A, B> r(f: B.() -> String, m: A.() -> B, s: () -> A): String = s().m().f()

fun main() {
    val s = g({ b -> "<" + b.toString() + ">" }, { a -> a + 1 }, { 41 })
    println(s.length.toString() + " " + s)
    pipe({ r -> println(r.size.toString() + " " + r) }, { t -> listOf(t, t) }, { "a" })
    println(r({ uppercase() + length }, { toString() + "x" }, { 7 }))
    println(listOf(g({ b -> b * 2 }, { a: String -> a.length }, { "abc" })))
}
