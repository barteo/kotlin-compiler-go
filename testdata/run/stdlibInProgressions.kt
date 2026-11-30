// in and !in a progression with a step, written in place: the
// progression's contains, as an expression and as a when condition.

fun inDownTo(x: Int) = x in 27 downTo 0 step 3

fun notInLongs(x: Long) = x !in 0L..10L step 2L

fun inUntil(x: Int) = x in 0 until 10 step 4

fun letter(c: Char) = when (c) {
    in 'a'..'z' step 2 -> "odd letter"
    !in 'a'..'e' step 1 -> "late letter"
    else -> "early letter"
}

val inRange = (1 in 27 downTo 0 step 1)

fun main() {
    println(listOf(inDownTo(3), inDownTo(4), inDownTo(27), inDownTo(28)))
    println(listOf(notInLongs(4), notInLongs(3), notInLongs(12)))
    println(listOf(inUntil(8), inUntil(9), inUntil(12)))
    println(listOf(letter('c'), letter('b'), letter('z')))
    println(inRange)
}
