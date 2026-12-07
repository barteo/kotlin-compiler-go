// A call that a lambda ends with, whose own lambda takes its parameter
// types from the lambda's expected result, which still has a variable of
// the outer call: S of State { ... } in flatMap's lambda is String, from
// State<String, B>, though B is inferred from that lambda (KT-63654). The
// inner lambda, checked with the outer call after the lambda it is in,
// captures that lambda's parameters.

data class State<S, out A>(private val action: (S) -> Pair<A, S>) {
    fun <B> flatMap(f: (A) -> State<S, B>): State<S, B> =
        State { s0: S ->
            val (a, s1) = action(s0)
            f(a).action(s1)
        }

    fun run(s: S): Pair<A, S> = action(s)
}

class Box<S, out A>(val get: (S) -> A)

fun <B> withBox(f: () -> Box<String, B>): B = f().get("hello")

fun <B> withIndexed(n: Int, f: (Int) -> Box<String, B>): List<B> = (0 until n).map { f(it).get("ab") }

fun <B> nested(f: (Int) -> List<Box<String, B>>): B = f(5)[0].get("abc")

fun main() {
    val s = State<String, Int> { it.length to "$it!" }
        .flatMap { i -> State { i.toLong() * 10 to "" } }
    println(s.run("four"))

    val t = State<String, Int> { 42 to it }
        .flatMap { i -> State { s -> (i + s.length) to s.uppercase() } }
        .flatMap { j -> State { s -> "$j/$s" to s.lowercase() } }
    println(t.run("abc"))

    println(withBox { Box { it.length } })
    println(withBox { Box { s -> s.reversed() } })
    val prefix = "p"
    println(withIndexed(3) { i -> Box { prefix + it.repeat(i) } })
    val n: Int = nested { i -> listOf(Box { i + it.length }) }
    println(n)
}
