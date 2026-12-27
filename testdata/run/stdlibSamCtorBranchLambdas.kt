// Branch lambdas passed to a SAM constructor: each takes the method's
// function type, as the parameter of K2's SAM constructor is.
fun interface F<A, B> { fun f(a: A): B }
fun interface G { fun g(a: String): Int }
fun <A, B> app(a: A, f: F<A, B>): B = f.f(a)

fun main() {
    for (b in listOf(true, false)) {
        println(app("abc", F<String, Int>(if (b) { { it.length } } else { { 1 } })))
        val fa: (String) -> Int = { it.length * 2 }
        val g1 = F<String, Int>(if (b) fa else { { 1 } })
        val g2 = G(if (b) { { it.length } } else { { 0 } })
        val g3 = Runnable(if (b) { { println("run") } } else { { println("skip") } })
        val g4 = F<String, Int>(when { b -> { s -> s.length } else -> { _ -> 2 } })
        val g5 = java.util.function.Function<String, Int>(if (b) { { it.length } } else { { 1 } })
        val g6 = F(if (b) { { s: String -> s.length + 10 } } else { { _: String -> 3 } })
        println(listOf(g1.f("xy"), g2.g("ab"), g4.f("abc"), g5.apply("abcd"), g6.f("q")))
        g3.run()
    }
}
