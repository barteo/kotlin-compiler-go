// An override not marked final in a final class is inlined: its lambda
// can break and continue the caller's loop, and return from the caller.
open class Base {
    open fun each(block: () -> Unit) {}
}

class Each : Base() {
    override inline fun each(block: () -> Unit) {
        block()
    }
}

inline operator fun ((Int) -> Int).plusAssign(p: (Int) -> Int) {
    println(this(p(1)))
}

inline operator fun ((Int) -> Int).minusAssign(p: (Int) -> Int) {
    this += p
}

inline fun <T> pick(p: (Int) -> T) = p(1)

fun firstEven(xs: IntArray, e: Each): Int {
    for (x in xs) {
        e.each {
            if (x % 2 != 0) continue
            if (x > 100) break
            return x
        }
    }
    return -1
}

fun main() {
    val e = Each()
    println(firstEven(intArrayOf(1, 3, 4, 6), e))
    println(firstEven(intArrayOf(1, 3, 101), e))
    var n = 0
    for (i in 1..5) {
        e.each { if (i == 3) continue; n += i }
    }
    println(n)
    val f: (Int) -> Int = { it }
    f -= { it + 1 }
    println(pick { it + 41 })
}
