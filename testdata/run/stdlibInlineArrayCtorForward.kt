// An inline function may pass its inline parameter on as an array
// constructor's init, as kotlinc does since
// ConsiderLambdaArrayConstructorsInlinableInBodiesOfInlineFunctions, through
// a type alias of Array too.
typealias MyDoubleArray = Array<Double>

inline fun doubles(size: Int, init: (Int) -> Double) = DoubleArray(size, init)
inline fun boxed(size: Int, init: (Int) -> Double) = MyDoubleArray(size, init)
inline fun strings(size: Int, init: (Int) -> String) = Array(size, init)
inline fun nested(size: Int, init: (Int) -> Double) = Array(size) { DoubleArray(size, init) }
inline fun cross(size: Int, crossinline init: (Int) -> Double) = DoubleArray(size, init)
inline fun named(size: Int, init: (Int) -> Int) = IntArray(init = init, size = size)

fun firstNegative(xs: List<Int>): Int {
    doubles(xs.size) { i -> if (xs[i] < 0) return i; xs[i].toDouble() }
    return -1
}

fun main() {
    println(doubles(3) { it * 1.5 }.toList())
    println(boxed(3) { it + 0.25 }.toList())
    println(strings(2) { "s$it" }.toList())
    println(nested(2) { it * 2.0 }.map { it.toList() })
    println(cross(2) { it - 1.0 }.toList())
    println(named(3) { it * it }.toList())
    println(firstNegative(listOf(1, 2, -3, 4)))
    println(firstNegative(listOf(1)))
}
