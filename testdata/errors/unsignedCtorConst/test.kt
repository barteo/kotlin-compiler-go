annotation class Anno(val u: UInt)

const val one = UInt(1)
const val big = UInt(-1)

@Anno(UInt(2))
fun f() {}

fun g(n: Int) {
    val u = UInt(n)
}
val n = 3
const val notConst = UInt(n) // ERROR only 'const val' can be used
