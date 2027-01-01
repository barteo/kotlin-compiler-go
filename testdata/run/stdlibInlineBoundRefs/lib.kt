@file:Suppress("NOTHING_TO_INLINE")
package lib

class Box(val s: String) {
    fun len(x: Int) = s.length + x
    inline fun self(): (Int) -> Int = this::len
    inline fun viaLambda(): () -> ((Int) -> Int) = { this::len }
}

@JvmInline
value class Meters(val m: Int) {
    fun plus(x: Int) = m + x
}

fun String.twice(n: Int) = repeat(n)

inline fun boundRef(b: Box): (Int) -> Int = b::len
inline fun boundExt(s: String): (Int) -> String = s::twice
inline fun boundValue(m: Meters): (Int) -> Int = m::plus
inline fun boundInLambda(b: Box, f: (Int) -> Int): Int {
    val g = b::len
    return f(g(1))
}
inline fun unbound(): (Box, Int) -> Int = Box::len
inline fun String.boundThis(): (Int) -> String = this::twice
