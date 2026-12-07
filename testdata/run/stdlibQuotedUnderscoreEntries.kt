// A destructuring entry `_`, in backticks, declares a variable named _,
// while _ declares none and calls no componentN().
class A {
    var calls = ""
    operator fun component1(): Int { calls += "1"; return 1 }
    operator fun component2(): Int { calls += "2"; return 2 }
}

fun main() {
    val a = A()
    val (`_`, c) = a
    println("${`_`} $c ${a.calls}")
    val (_, d) = a
    println("$d ${a.calls}")
    for ((x, `_`) in listOf(A())) println("$x ${`_`}")
    listOf(A()).forEach { (`_`, y) -> println(`_` + y) }
    run {
        val [e, `_`] = A()
        println("$e ${`_`}")
    }
}
