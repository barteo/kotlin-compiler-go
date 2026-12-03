// A value of a type parameter bounded by Boolean is a condition.
fun <T: Boolean> f(x: T): Int {
    var n = 0
    if (x) n += 1
    when { x -> n += 10 }
    when (x) { is Boolean if x -> n += 100; else -> {} }
    while (x && n < 1000) n += 1000
    if (!x) n = -1
    return n
}
fun g(a: Any): String = if (a is Boolean && a) "yes" else "no"
fun main() { println(f(true)); println(f(false)); println(g(true)); println(g(1)) }
