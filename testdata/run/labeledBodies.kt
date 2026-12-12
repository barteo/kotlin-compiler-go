// The bodies of loops, ifs and when branches written as labeled braces,
// while (c) a@ { ... }, are blocks, as in kotlinc, not lambdas that are
// never invoked.

fun main() {
    var i = 0
    while (i < 3) a@ {
        i++
        println("while $i")
    }
    do b@ { i-- } while (i > 1)
    println("do $i")
    for (x in 1..2) c@ { println("for $x") }
    val v = if (i == 1) d@ { println("then"); 5 } else e@ { 6 }
    println(v)
    when (v) {
        5 -> f@ { println("when") }
        else -> {}
    }
    outer@ for (x in 1..10) {
        for (y in 1..10) {
            if (y == 2) continue@outer
            if (x == 3) break@outer
            println("$x $y")
        }
    }
}
